package handler_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-freelancer/internal/model"
	"go-freelancer/internal/service"
)

const (
	testWebhookSecret = "test-webhook-secret"
	testVerifyToken   = "test-verify-token"
)

// signWebhookBody returns the X-Hub-Signature-256 header value Meta would send.
func signWebhookBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestWhatsAppWebhookHandler(t *testing.T) {
	t.Setenv("WHATSAPP_WEBHOOK_SECRET", testWebhookSecret)
	t.Setenv("WHATSAPP_VERIFY_TOKEN", testVerifyToken)
	mux, _, token, _ := setupTestApp()
	authHeader := "Bearer " + token

	// 1. First add a WhatsApp sender via authenticated settings API
	senderReq := map[string]string{
		"name":  "Klaas Bouwer",
		"phone": "06 9876 5432",
	}
	body, _ := json.Marshal(senderReq)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/whatsapp/senders", bytes.NewReader(body))
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 for adding sender, got %d: %s", rr.Code, rr.Body.String())
	}

	// 2. Webhook verification GET request (Meta webhook validation)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/webhooks/whatsapp?hub.mode=subscribe&hub.challenge=test_challenge_123&hub.verify_token="+testVerifyToken, nil)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || rr.Body.String() != "test_challenge_123" {
		t.Fatalf("expected 200 and challenge string, got code %d body %s", rr.Code, rr.Body.String())
	}

	// 3. Webhook POST request from registered sender
	wbReq := service.WhatsAppWebhookMessage{
		From:        "+31698765432",
		Type:        "image",
		Caption:     "Gamma bon voor verf",
		MediaBase64: "data:image/jpeg;base64,/9j/4AAQSkZJRg==",
		MimeType:    "image/jpeg",
	}
	wbBody, _ := json.Marshal(wbReq)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/whatsapp", bytes.NewReader(wbBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signWebhookBody(testWebhookSecret, wbBody))
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for whatsapp webhook, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	if err := json.NewDecoder(rr.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode webhook response: %v", err)
	}

	if res["status"] != "processing" {
		t.Fatalf("expected status processing, got %v", res["status"])
	}
	expID, ok := res["expense_id"].(string)
	if !ok || expID == "" {
		t.Fatalf("expected non-empty expense_id")
	}

	// 4. Verify expense is created in the company's expenses list
	req = httptest.NewRequest(http.MethodGet, "/api/v1/expenses/"+expID, nil)
	req.Header.Set("Authorization", authHeader)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 fetching expense, got %d", rr.Code)
	}

	var expRes struct {
		Expense model.Expense `json:"expense"`
	}
	_ = json.NewDecoder(rr.Body).Decode(&expRes)
	if expRes.Expense.Source != "whatsapp" {
		t.Fatalf("expected source whatsapp, got %s", expRes.Expense.Source)
	}
}

// SCRUM-35: the webhook must never accept unverified requests, also when the
// secret or verify token is not configured.
func TestWhatsAppWebhookRejectsUnverifiedRequests(t *testing.T) {
	body := []byte(`{"from":"+31698765432","type":"text"}`)

	post := func(t *testing.T, signature string) int {
		t.Helper()
		mux, _, _, _ := setupTestApp()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/whatsapp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if signature != "" {
			req.Header.Set("X-Hub-Signature-256", signature)
		}
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		return rr.Code
	}

	handshake := func(t *testing.T, verifyToken string) int {
		t.Helper()
		mux, _, _, _ := setupTestApp()
		url := "/api/v1/webhooks/whatsapp?hub.mode=subscribe&hub.challenge=abc"
		if verifyToken != "" {
			url += "&hub.verify_token=" + verifyToken
		}
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		return rr.Code
	}

	t.Run("POST without secret configured", func(t *testing.T) {
		t.Setenv("WHATSAPP_WEBHOOK_SECRET", "")
		if code := post(t, ""); code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", code)
		}
		// A signature made with an empty key must not pass either.
		if code := post(t, signWebhookBody("", body)); code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for empty-key signature, got %d", code)
		}
	})

	t.Run("POST without signature", func(t *testing.T) {
		t.Setenv("WHATSAPP_WEBHOOK_SECRET", testWebhookSecret)
		if code := post(t, ""); code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", code)
		}
	})

	t.Run("POST with wrong signature", func(t *testing.T) {
		t.Setenv("WHATSAPP_WEBHOOK_SECRET", testWebhookSecret)
		if code := post(t, signWebhookBody("wrong-secret", body)); code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", code)
		}
	})

	t.Run("handshake without verify token configured", func(t *testing.T) {
		t.Setenv("WHATSAPP_VERIFY_TOKEN", "")
		if code := handshake(t, ""); code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", code)
		}
		if code := handshake(t, "anything"); code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", code)
		}
	})

	t.Run("handshake with wrong verify token", func(t *testing.T) {
		t.Setenv("WHATSAPP_VERIFY_TOKEN", testVerifyToken)
		if code := handshake(t, "wrong"); code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", code)
		}
	})
}
