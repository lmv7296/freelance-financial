package handler_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go-freelancer/internal/handler"
	"go-freelancer/internal/middleware"
	"go-freelancer/internal/model"
	"go-freelancer/internal/repository"
	"go-freelancer/internal/service"
	"go-freelancer/internal/service/report"
	"go-freelancer/internal/service/tax"
)

// recordingSender keeps every email, so tests can read the links in them.
type recordingSender struct {
	mu   sync.Mutex
	sent []service.EmailMessage
}

func (s *recordingSender) SendEmail(_ context.Context, msg service.EmailMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, msg)
	return nil
}

func (s *recordingSender) matching(to, subject string) []service.EmailMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []service.EmailMessage
	for _, m := range s.sent {
		if m.To == to && strings.Contains(m.Subject, subject) {
			out = append(out, m)
		}
	}
	return out
}

func (s *recordingSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

// waitFor waits for an email: the forgot-password request sends it in the background.
func (s *recordingSender) waitFor(t *testing.T, to, subject string) service.EmailMessage {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if got := s.matching(to, subject); len(got) > 0 {
			return got[len(got)-1]
		}
	}
	t.Fatalf("no email %q to %s", subject, to)
	return service.EmailMessage{}
}

const resetSubject = "nieuw wachtwoord"

var resetLink = regexp.MustCompile(`/reset-password\?token=([0-9a-f]+)`)

func resetToken(t *testing.T, msg service.EmailMessage) string {
	t.Helper()
	m := resetLink.FindStringSubmatch(msg.BodyText)
	if m == nil {
		t.Fatalf("no reset link in email: %s", msg.BodyText)
	}
	return m[1]
}

func setupPasswordResetApp() (http.Handler, *recordingSender, repository.UserRepository) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	companyRepo := repository.NewMemoryCompanyRepository()
	userRepo := repository.NewMemoryUserRepository(companyRepo)
	sessionRepo := repository.NewMemorySessionRepository()
	settingsRepo := repository.NewMemorySettingsRepository(companyRepo)
	expenseRepo := repository.NewMemoryExpenseRepository("./uploads/receipts")
	clientRepo := repository.NewMemoryClientInvoiceRepository()
	taxVaultRepo := repository.NewMemoryTaxVaultRepository(companyRepo)
	sender := &recordingSender{}

	authSvc := service.NewAuthService(userRepo, sessionRepo, companyRepo, settingsRepo, taxVaultRepo, sender)
	expenseSvc := service.NewExpenseService(expenseRepo, clientRepo)
	h := handler.New(
		service.New(repository.NewMemoryRepository()), authSvc,
		service.NewSettingsService(settingsRepo, clientRepo, taxVaultRepo), expenseSvc,
		tax.NewTaxVaultService(taxVaultRepo, expenseRepo, clientRepo),
		report.NewReportService(companyRepo, clientRepo, expenseRepo, taxVaultRepo),
		service.NewWhatsAppService(settingsRepo, expenseSvc, service.NewDefaultReceiptExtractor(), logger),
		service.NewClientInvoiceService(clientRepo, settingsRepo, taxVaultRepo), logger, false,
	)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux, middleware.NewRateLimiter(1000, 1000))
	return mux, sender, userRepo
}

func login(t *testing.T, mux http.Handler, email, password string) int {
	t.Helper()
	return doJSON(t, mux, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}).Code
}

func TestForgotPassword_ResetWithTheLinkFromTheEmail(t *testing.T) {
	mux, sender, _ := setupPasswordResetApp()
	const email = "reset@example.test"
	oldSession := registerUser(t, mux, email) // password "Password123!"

	rr := doJSON(t, mux, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]string{"email": "  Reset@Example.test "})
	if rr.Code != http.StatusOK {
		t.Fatalf("forgot-password: %d %s", rr.Code, rr.Body.String())
	}
	token := resetToken(t, sender.waitFor(t, email, resetSubject))

	// A too short password is refused, and the link keeps working
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": token, "password": "short"})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("short password: want 422, got %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, mux, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": token, "password": "BrandNewPassword1"})
	if rr.Code != http.StatusOK {
		t.Fatalf("reset-password: %d %s", rr.Code, rr.Body.String())
	}

	if code := login(t, mux, email, "Password123!"); code != http.StatusUnauthorized {
		t.Errorf("old password should no longer work, got %d", code)
	}
	if code := login(t, mux, email, "BrandNewPassword1"); code != http.StatusOK {
		t.Errorf("new password should work, got %d", code)
	}
	if rr := doJSON(t, mux, http.MethodGet, "/api/v1/auth/me", oldSession, nil); rr.Code != http.StatusUnauthorized {
		t.Errorf("sessions from before the reset should be logged out, got %d", rr.Code)
	}

	// The link works only once
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": token, "password": "AnotherPassword1"})
	if rr.Code != http.StatusBadRequest {
		t.Errorf("reused link: want 400, got %d", rr.Code)
	}

	sender.waitFor(t, email, "Je wachtwoord is gewijzigd")
}

func TestForgotPassword_SameAnswerForUnknownAddress(t *testing.T) {
	mux, sender, _ := setupPasswordResetApp()
	registerUser(t, mux, "known@example.test")

	known := doJSON(t, mux, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]string{"email": "known@example.test"})
	unknown := doJSON(t, mux, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]string{"email": "nobody@example.test"})
	if known.Code != unknown.Code || known.Body.String() != unknown.Body.String() {
		t.Errorf("answers differ: %d %s vs %d %s", known.Code, known.Body.String(), unknown.Code, unknown.Body.String())
	}

	sender.waitFor(t, "known@example.test", resetSubject)
	time.Sleep(100 * time.Millisecond)
	if got := sender.matching("nobody@example.test", ""); len(got) != 0 {
		t.Errorf("no email should go to an address without an account, got %d", len(got))
	}
}

func TestForgotPassword_SecondRequestWithinAMinuteIsIgnored(t *testing.T) {
	mux, sender, _ := setupPasswordResetApp()
	const email = "twice@example.test"
	registerUser(t, mux, email)

	doJSON(t, mux, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]string{"email": email})
	first := resetToken(t, sender.waitFor(t, email, resetSubject))
	doJSON(t, mux, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]string{"email": email})
	time.Sleep(100 * time.Millisecond)

	if got := sender.matching(email, resetSubject); len(got) != 1 {
		t.Errorf("want 1 reset email, got %d", len(got))
	}
	rr := doJSON(t, mux, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": first, "password": "BrandNewPassword1"})
	if rr.Code != http.StatusOK {
		t.Errorf("the first link should still work: %d %s", rr.Code, rr.Body.String())
	}
}

func TestResetPassword_ExpiredOrUnknownLink(t *testing.T) {
	mux, _, userRepo := setupPasswordResetApp()
	registerUser(t, mux, "expired@example.test")
	user, err := userRepo.GetByEmail(context.Background(), "expired@example.test")
	if err != nil {
		t.Fatal(err)
	}
	const plain = "0123456789abcdef0123456789abcdef"
	err = userRepo.SavePasswordResetToken(context.Background(), &model.PasswordResetToken{
		UserID: user.ID, TokenHash: sha256Hex(plain),
		ExpiresAt: time.Now().Add(-time.Minute), CreatedAt: time.Now().Add(-61 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}

	for name, token := range map[string]string{"expired": plain, "unknown": "deadbeef", "empty": ""} {
		rr := doJSON(t, mux, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": token, "password": "BrandNewPassword1"})
		if rr.Code != http.StatusBadRequest {
			t.Errorf("%s link: want 400, got %d %s", name, rr.Code, rr.Body.String())
		}
	}
	if code := login(t, mux, "expired@example.test", "Password123!"); code != http.StatusOK {
		t.Errorf("the password should be unchanged, login got %d", code)
	}
}

func TestSecurityEmails_OnPasswordAndEmailChange(t *testing.T) {
	mux, sender, _ := setupPasswordResetApp()
	const oldEmail = "owner@example.test"
	token := registerUser(t, mux, oldEmail)

	rr := doJSON(t, mux, http.MethodPost, "/api/v1/auth/change-password", token, map[string]string{"current_password": "Password123!", "new_password": "ChangedPassword1"})
	if rr.Code != http.StatusOK {
		t.Fatalf("change-password: %d %s", rr.Code, rr.Body.String())
	}
	sender.waitFor(t, oldEmail, "Je wachtwoord is gewijzigd")

	rr = doJSON(t, mux, http.MethodPatch, "/api/v1/me/email", token, map[string]string{"new_email": "new-owner@example.test", "current_password": "ChangedPassword1"})
	if rr.Code != http.StatusOK {
		t.Fatalf("change email: %d %s", rr.Code, rr.Body.String())
	}
	notice := sender.waitFor(t, oldEmail, "e-mailadres van je account is gewijzigd")
	if !strings.Contains(notice.BodyText, "new-owner@example.test") {
		t.Errorf("the notice should name the new address: %s", notice.BodyText)
	}
	sender.waitFor(t, "new-owner@example.test", "Verifieer")

	// A wrong current password changes nothing and sends nothing
	before := sender.count()
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/auth/change-password", token, map[string]string{"current_password": "wrong-password", "new_password": "Whatever1234"})
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("wrong current password: want 401, got %d", rr.Code)
	}
	if sender.count() != before {
		t.Errorf("a refused change should send no email")
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
