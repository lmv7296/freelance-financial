package handler_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"go-freelancer/internal/model"
)

type invoiceBody struct {
	Invoice model.Invoice `json:"invoice"`
}

func createInvoice(t *testing.T, mux http.Handler, token string, payload map[string]any) model.Invoice {
	t.Helper()
	if _, ok := payload["line_items"]; !ok {
		payload["line_items"] = []map[string]any{{"description": "Arbeid", "quantity": 2, "unit_price_cents": 5000}}
	}
	rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, payload)
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST /invoices: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	return decode[invoiceBody](t, rr).Invoice
}

func TestInvoiceDraftEditAndDelete(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	jan := createClient(t, mux, token, map[string]any{"name": "Jan"})
	piet := createClient(t, mux, token, map[string]any{"name": "Piet"})

	draft := createInvoice(t, mux, token, map[string]any{
		"client_id": jan.ID, "status": "DRAFT", "issue_date": "2026-11-02", "vat_rate": 21,
	})

	// A draft can be fully edited; totals are recalculated
	rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, map[string]any{
		"client_id":   piet.ID,
		"description": "Nieuwe badkamer",
		"vat_rate":    9,
		"line_items":  []map[string]any{{"description": "Tegels", "quantity": 3, "unit_price_cents": 10000}},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("edit draft: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	edited := decode[invoiceBody](t, rr).Invoice
	if edited.ClientName != "Piet" || edited.Description != "Nieuwe badkamer" {
		t.Errorf("edit not applied: client %q, description %q", edited.ClientName, edited.Description)
	}
	if edited.SubtotalCents != 30000 || edited.VatAmountCents != 2700 || edited.TotalCents != 32700 {
		t.Errorf("totals not recalculated: %d / %d / %d", edited.SubtotalCents, edited.VatAmountCents, edited.TotalCents)
	}

	// An issue date after the due date is refused
	rr = doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, map[string]any{"issue_date": "2027-01-01"})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("issue after due: expected 422, got %d: %s", rr.Code, rr.Body.String())
	}

	// Once sent, the content is locked and it can't go back to draft or be deleted
	rr = doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, map[string]any{"status": "SENT"})
	if rr.Code != http.StatusOK {
		t.Fatalf("send draft: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	for name, body := range map[string]map[string]any{
		"edit sent":     {"description": "stiekem aangepast"},
		"back to draft": {"status": "DRAFT"},
	} {
		rr = doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, body)
		want := http.StatusConflict
		if name == "back to draft" {
			want = http.StatusUnprocessableEntity
		}
		if rr.Code != want {
			t.Errorf("%s: expected %d, got %d: %s", name, want, rr.Code, rr.Body.String())
		}
	}
	if rr := doJSON(t, mux, http.MethodDelete, "/api/v1/invoices/"+draft.ID, token, nil); rr.Code != http.StatusConflict {
		t.Errorf("delete sent: expected 409, got %d: %s", rr.Code, rr.Body.String())
	}
	// Cancelling is still possible
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, map[string]any{"status": "CANCELLED"}); rr.Code != http.StatusOK {
		t.Errorf("cancel sent: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	// A draft can be deleted
	other := createInvoice(t, mux, token, map[string]any{"client_id": jan.ID, "status": "DRAFT"})
	if rr := doJSON(t, mux, http.MethodDelete, "/api/v1/invoices/"+other.ID, token, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("delete draft: expected 204, got %d: %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, mux, http.MethodDelete, "/api/v1/invoices/"+other.ID, token, nil); rr.Code != http.StatusNotFound {
		t.Errorf("delete again: expected 404, got %d", rr.Code)
	}

	// Another company can't touch it
	stranger := registerUser(t, mux, "vreemde@example.nl")
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, stranger, map[string]any{"status": "PAID"}); rr.Code != http.StatusNotFound {
		t.Errorf("other company edit: expected 404, got %d", rr.Code)
	}
}

func TestInvoicePDFAndPublicLink(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	client := createClient(t, mux, token, map[string]any{"name": "Jan"})
	sent := createInvoice(t, mux, token, map[string]any{"client_id": client.ID})
	draft := createInvoice(t, mux, token, map[string]any{"client_id": client.ID, "status": "DRAFT"})

	rr := doJSON(t, mux, http.MethodGet, "/api/v1/invoices/"+sent.ID+"/pdf", token, nil)
	if rr.Code != http.StatusOK || !bytes.HasPrefix(rr.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("pdf: expected a PDF, got %d %q", rr.Code, rr.Body.String()[:min(60, rr.Body.Len())])
	}
	if cd := rr.Header().Get("Content-Disposition"); !strings.Contains(cd, "Factuur_INV-2026-0001.pdf") {
		t.Errorf("unexpected file name: %s", cd)
	}
	// Drafts can be downloaded too (stamped CONCEPT), just not shared
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/invoices/"+draft.ID+"/pdf", token, nil); rr.Code != http.StatusOK {
		t.Errorf("draft pdf: expected 200, got %d", rr.Code)
	}
	if rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+draft.ID+"/share", token, nil); rr.Code != http.StatusConflict {
		t.Errorf("share draft: expected 409, got %d", rr.Code)
	}
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/invoices/"+sent.ID+"/pdf", "", nil); rr.Code != http.StatusUnauthorized {
		t.Errorf("pdf without login: expected 401, got %d", rr.Code)
	}

	// Sharing gives the same link every time
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+sent.ID+"/share", token, nil)
	link := decode[struct {
		URL string `json:"url"`
	}](t, rr).URL
	again := decode[struct {
		URL string `json:"url"`
	}](t, doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+sent.ID+"/share", token, nil)).URL
	if !strings.Contains(link, "/pay/") || link != again {
		t.Fatalf("expected a stable /pay/ link, got %q and %q", link, again)
	}
	pubToken := link[strings.LastIndex(link, "/")+1:]

	// The client can open it without logging in
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/public/invoices/"+pubToken, "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("public invoice: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	pub := decode[model.PublicInvoice](t, rr)
	if pub.Invoice.ID != sent.ID || pub.Client.Name != "Jan" || pub.PaymentReference != sent.InvoiceNumber {
		t.Errorf("unexpected public invoice: %+v", pub)
	}
	if strings.Contains(rr.Body.String(), pubToken) {
		t.Error("the response should not repeat the token")
	}
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/public/invoices/"+pubToken+"/pdf", "", nil); rr.Code != http.StatusOK {
		t.Errorf("public pdf: expected 200, got %d", rr.Code)
	}

	// Wrong tokens and cancelled invoices are not found
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/public/invoices/"+strings.Repeat("0", 48), "", nil); rr.Code != http.StatusNotFound {
		t.Errorf("wrong token: expected 404, got %d", rr.Code)
	}
	doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+sent.ID, token, map[string]any{"status": "CANCELLED"})
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/public/invoices/"+pubToken, "", nil); rr.Code != http.StatusNotFound {
		t.Errorf("cancelled invoice link: expected 404, got %d", rr.Code)
	}
}

func TestInvoiceReminder(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	noEmail := createClient(t, mux, token, map[string]any{"name": "Zonder mail"})
	withEmail := createClient(t, mux, token, map[string]any{"name": "Jan", "email": "jan@example.nl"})

	inv := createInvoice(t, mux, token, map[string]any{"client_id": noEmail.ID})
	if rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+inv.ID+"/reminder", token, nil); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("client without email: expected 422, got %d: %s", rr.Code, rr.Body.String())
	}

	inv = createInvoice(t, mux, token, map[string]any{"client_id": withEmail.ID})
	rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+inv.ID+"/reminder", token, map[string]any{"lang": "nl"})
	if rr.Code != http.StatusOK {
		t.Fatalf("reminder: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if decode[invoiceBody](t, rr).Invoice.LastRemindedAt == nil {
		t.Error("expected last_reminded_at to be set")
	}
	// Right away again: refused, so a double click doesn't send two mails
	if rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+inv.ID+"/reminder", token, nil); rr.Code != http.StatusConflict {
		t.Errorf("second reminder: expected 409, got %d", rr.Code)
	}

	paid := createInvoice(t, mux, token, map[string]any{"client_id": withEmail.ID, "status": "PAID"})
	if rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices/"+paid.ID+"/reminder", token, nil); rr.Code != http.StatusConflict {
		t.Errorf("paid invoice: expected 409, got %d", rr.Code)
	}
}

func TestInvoiceExportCSV(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	client := createClient(t, mux, token, map[string]any{"name": "=HYPERLINK(\"x\")"})
	createInvoice(t, mux, token, map[string]any{"client_id": client.ID, "status": "PAID"})
	createInvoice(t, mux, token, map[string]any{"client_id": client.ID, "status": "DRAFT"})
	// Sent long ago, so overdue
	createInvoice(t, mux, token, map[string]any{"client_id": client.ID, "issue_date": "2025-01-01"})

	rr := doJSON(t, mux, http.MethodGet, "/api/v1/invoices/export", token, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("export: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if lines := strings.Count(strings.TrimSpace(body), "\n"); lines != 3 {
		t.Errorf("expected header + 3 rows, got %d lines:\n%s", lines+1, body)
	}
	if !strings.Contains(body, "'=HYPERLINK") {
		t.Errorf("formula-like client name should be neutralised:\n%s", body)
	}
	if !strings.Contains(body, "100,00;21;21,00;121,00") {
		t.Errorf("expected Dutch decimal amounts:\n%s", body)
	}

	rr = doJSON(t, mux, http.MethodGet, "/api/v1/invoices/export?status=OVERDUE", token, nil)
	if got := strings.Count(strings.TrimSpace(rr.Body.String()), "\n"); got != 1 || !strings.Contains(rr.Body.String(), "Verlopen") {
		t.Errorf("overdue filter: expected 1 row, got:\n%s", rr.Body.String())
	}
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/invoices/export?status=nonsense", token, nil); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad status: expected 422, got %d", rr.Code)
	}
}
