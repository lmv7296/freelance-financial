package handler_test

// SCRUM-48: one company must never see or change another company's data.
//
// The same scenario runs twice:
//   - against the in-memory repositories (always), which catches a handler or
//     service that forgets to pass the company along;
//   - against real Postgres when TEST_DATABASE_URL is set, which catches a SQL
//     query that forgets `WHERE company_id = ...`. That database is migrated with
//     the app's own migrations; point it at a throwaway database, e.g.
//     `make test-isolation` in api/.
//
// When you add a route, add it to the scenario below.

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"go-freelancer/internal/handler"
	"go-freelancer/internal/middleware"
	"go-freelancer/internal/model"
	"go-freelancer/internal/repository"
	"go-freelancer/internal/service"
	"go-freelancer/internal/service/report"
	"go-freelancer/internal/service/tax"
	"go-freelancer/migrations"
)

// isolationRepos are the repositories one app instance runs on.
type isolationRepos struct {
	company  repository.CompanyRepository
	user     repository.UserRepository
	session  repository.SessionRepository
	settings repository.SettingsRepository
	expense  repository.ExpenseRepository
	client   repository.ClientInvoiceRepository
	taxVault repository.TaxVaultRepository
}

func buildIsolationMux(r isolationRepos) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := service.NewAuthService(r.user, r.session, r.company, r.settings, r.taxVault, service.NewLoggingEmailSender(logger))
	settingsSvc := service.NewSettingsService(r.settings, r.client, r.taxVault)
	expenseSvc := service.NewExpenseService(r.expense, r.client)
	clientInvSvc := service.NewClientInvoiceService(r.client, r.settings, r.taxVault)
	taxVaultSvc := tax.NewTaxVaultService(r.taxVault, r.expense, r.client)
	reportSvc := report.NewReportService(r.company, r.client, r.expense, r.taxVault)
	whatsAppSvc := service.NewWhatsAppService(r.settings, expenseSvc, service.NewDefaultReceiptExtractor(), logger)
	h := handler.New(service.New(repository.NewMemoryRepository()), authSvc, settingsSvc, expenseSvc, taxVaultSvc, reportSvc, whatsAppSvc, clientInvSvc, logger, false)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux, middleware.NewRateLimiter(1000, 1000))
	return mux
}

func TestTenantIsolation_Memory(t *testing.T) {
	companyRepo := repository.NewMemoryCompanyRepository()
	mux := buildIsolationMux(isolationRepos{
		company:  companyRepo,
		user:     repository.NewMemoryUserRepository(companyRepo),
		session:  repository.NewMemorySessionRepository(),
		settings: repository.NewMemorySettingsRepository(companyRepo),
		expense:  repository.NewMemoryExpenseRepository("./uploads/receipts"),
		client:   repository.NewMemoryClientInvoiceRepository(),
		taxVault: repository.NewMemoryTaxVaultRepository(companyRepo),
	})
	runTenantIsolationScenario(t, mux)
}

func TestTenantIsolation_Postgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; run `make test-isolation` to check the SQL queries too")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetLogger(goose.NopLogger())
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}

	mux := buildIsolationMux(isolationRepos{
		company:  repository.NewPostgresCompanyRepository(db),
		user:     repository.NewPostgresUserRepository(db),
		session:  repository.NewPostgresSessionRepository(db),
		settings: repository.NewPostgresSettingsRepository(db, t.TempDir()),
		expense:  repository.NewPostgresExpenseRepository(db, t.TempDir()),
		client:   repository.NewPostgresClientInvoiceRepository(db),
		taxVault: repository.NewPostgresTaxVaultRepository(db),
	})
	runTenantIsolationScenario(t, mux)
}

// runTenantIsolationScenario lets company A create one of everything, then has
// company B try every route on it. Every name A uses contains a unique marker, so
// any response to B that contains the marker is a leak.
func runTenantIsolationScenario(t *testing.T, mux http.Handler) {
	nonce := fmt.Sprintf("%d", time.Now().UnixNano())
	marker := "TENANTA" + nonce
	tokenA := registerUser(t, mux, "a-"+nonce+"@example.nl")
	tokenB := registerUser(t, mux, fmt.Sprintf("b-%d@example.nl", time.Now().UnixNano()+1)) // must not contain nonce

	must := func(rr interface{ Result() *http.Response }, want int, what string) {
		t.Helper()
		if res := rr.Result(); res.StatusCode != want {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("setup %s: expected %d, got %d: %s", what, want, res.StatusCode, body)
		}
	}

	// --- Company A creates one of everything -------------------------------
	completeCompany(t, mux, tokenA, "standard")
	companyName := "Bedrijf " + marker
	must(doJSON(t, mux, http.MethodPatch, "/api/v1/settings/company", tokenA,
		model.CompanySettings{CompanyName: &companyName}), http.StatusOK, "company settings")
	must(doJSON(t, mux, http.MethodPatch, "/api/v1/settings/invoice-defaults", tokenA, model.InvoiceDefaults{
		PaymentTermDays: 21, NumberPrefix: "TA" + nonce[len(nonce)-6:] + "-", NextNumber: 7, NumberPadding: 4, DefaultVatRate: 21,
	}), http.StatusOK, "invoice defaults")
	must(doJSON(t, mux, http.MethodPut, "/api/v1/settings/lists", tokenA, map[string]any{
		"lists": model.CompanyLists{
			Merchants:      []model.QuickSelectMerchant{{Name: "Winkel " + marker}},
			Categories:     []string{"Categorie " + marker},
			PaymentMethods: []string{"Betaling " + marker},
		},
	}), http.StatusOK, "lists")

	client := createClient(t, mux, tokenA, map[string]any{"name": "Klant " + marker, "address_line1": "Straat " + marker})

	rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices", tokenA, map[string]any{
		"client_id":   client.ID,
		"description": "Werk " + marker,
		"line_items":  []map[string]any{{"description": "Uren " + marker, "quantity": 1, "unit_price_cents": 1234567}},
	})
	must(rr, http.StatusCreated, "invoice")
	invoice := decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice

	rr = doJSON(t, mux, http.MethodPost, "/api/v1/expenses", tokenA, map[string]any{
		"merchant_name": "Leverancier " + marker,
		"receipt_date":  time.Now().Format(time.DateOnly),
		"total_amount":  121.00,
		"notes":         "Notitie " + marker,
		"client_id":     client.ID,
		"invoice_id":    invoice.ID,
		"receipt_url":   "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=",
	})
	must(rr, http.StatusCreated, "expense")
	expense := decode[struct {
		Expense model.Expense `json:"expense"`
	}](t, rr).Expense

	rr = doJSON(t, mux, http.MethodPost, "/api/v1/settings/whatsapp/senders", tokenA, map[string]any{
		"name": "Collega " + marker, "phone": "06 " + nonce[len(nonce)-8:],
	})
	must(rr, http.StatusCreated, "whatsapp sender")
	sender := decode[struct {
		Sender model.WhatsAppSender `json:"sender"`
	}](t, rr).Sender

	// --- B must not see any of it -----------------------------------------
	readRoutes := []string{
		"/api/v1/auth/me",
		"/api/v1/config",
		"/api/v1/settings/lists",
		"/api/v1/expenses",
		"/api/v1/clients",
		"/api/v1/invoices",
		"/api/v1/settings/company",
		"/api/v1/settings/invoice-defaults",
		"/api/v1/settings/whatsapp",
		"/api/v1/me/preferences",
		"/api/v1/tax-vault",
		"/api/v1/tax-profile",
		"/api/v1/tax-vault/export-options",
		"/api/v1/tax-vault/exports",
		"/api/v1/reports/options",
	}
	for _, path := range readRoutes {
		rr := doJSON(t, mux, http.MethodGet, path, tokenB, nil)
		if strings.Contains(rr.Body.String(), nonce) {
			t.Errorf("GET %s as company B returns company A's data: %s", path, rr.Body.String())
		}
	}

	// --- B must not read or change A's records by ID ----------------------
	idRoutes := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/expenses/" + expense.ID, nil},
		{http.MethodPatch, "/api/v1/expenses/" + expense.ID, map[string]any{"merchant_name": "Gekaapt"}},
		{http.MethodDelete, "/api/v1/expenses/" + expense.ID, nil},
		{http.MethodGet, expense.ReceiptURL, nil},
		{http.MethodPatch, "/api/v1/clients/" + client.ID, map[string]any{"name": "Gekaapt"}},
		{http.MethodPatch, "/api/v1/invoices/" + invoice.ID, map[string]any{"status": "CANCELLED"}},
		{http.MethodPatch, "/api/v1/settings/whatsapp/senders/" + sender.ID, map[string]any{"name": "Gekaapt"}},
		{http.MethodDelete, "/api/v1/settings/whatsapp/senders/" + sender.ID, nil},
	}
	for _, r := range idRoutes {
		rr := doJSON(t, mux, r.method, r.path, tokenB, r.body)
		if rr.Code < 400 {
			t.Errorf("%s %s as company B: expected an error, got %d: %s", r.method, r.path, rr.Code, rr.Body.String())
		}
		if strings.Contains(rr.Body.String(), nonce) {
			t.Errorf("%s %s as company B leaks company A's data: %s", r.method, r.path, rr.Body.String())
		}
	}

	// --- B must not link its own records to A's client or invoice ---------
	crossRefs := []struct {
		what   string
		method string
		path   string
		body   any
	}{
		{"invoice for A's client", http.MethodPost, "/api/v1/invoices", map[string]any{
			"client_id": client.ID, "line_items": []map[string]any{{"quantity": 1, "unit_price_cents": 100}},
		}},
		{"expense linked to A's client", http.MethodPost, "/api/v1/expenses", map[string]any{
			"merchant_name": "Eigen winkel", "total_amount": 10.0, "client_id": client.ID,
		}},
		{"expense linked to A's invoice", http.MethodPost, "/api/v1/expenses", map[string]any{
			"merchant_name": "Eigen winkel", "total_amount": 10.0, "invoice_id": invoice.ID,
		}},
	}
	for _, c := range crossRefs {
		rr := doJSON(t, mux, c.method, c.path, tokenB, c.body)
		if rr.Code < 400 {
			t.Errorf("company B created an %s: got %d: %s", c.what, rr.Code, rr.Body.String())
		}
	}
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/expenses", tokenB, map[string]any{"merchant_name": "Eigen winkel", "total_amount": 10.0})
	must(rr, http.StatusCreated, "company B's own expense")
	ownExpense := decode[struct {
		Expense model.Expense `json:"expense"`
	}](t, rr).Expense
	for field, id := range map[string]string{"client_id": client.ID, "invoice_id": invoice.ID} {
		rr := doJSON(t, mux, http.MethodPatch, "/api/v1/expenses/"+ownExpense.ID, tokenB, map[string]any{field: id})
		if rr.Code < 400 {
			t.Errorf("company B linked its expense to company A's record via %s: got %d: %s", field, rr.Code, rr.Body.String())
		}
	}

	// --- A's data is unchanged --------------------------------------------
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/expenses/"+expense.ID, tokenA, nil)
	if rr.Code != http.StatusOK || decode[struct {
		Expense model.Expense `json:"expense"`
	}](t, rr).Expense.MerchantName != "Leverancier "+marker {
		t.Errorf("company A's expense changed or disappeared: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, mux, http.MethodGet, expense.ReceiptURL, tokenA, nil); rr.Code != http.StatusOK {
		t.Errorf("company A can no longer download its receipt: %d", rr.Code)
	}
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/clients", tokenA, nil)
	if !strings.Contains(rr.Body.String(), "Klant "+marker) || strings.Contains(rr.Body.String(), "Gekaapt") {
		t.Errorf("company A's client changed: %s", rr.Body.String())
	}
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/invoices", tokenA, nil)
	invoices := decode[struct {
		Invoices []model.Invoice `json:"invoices"`
	}](t, rr).Invoices
	if len(invoices) != 1 || invoices[0].Status == model.InvoiceStatusCancelled {
		t.Errorf("company A's invoice changed: %+v", invoices)
	}
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/settings/whatsapp", tokenA, nil)
	if !strings.Contains(rr.Body.String(), "Collega "+marker) {
		t.Errorf("company A's WhatsApp sender changed or disappeared: %s", rr.Body.String())
	}
}
