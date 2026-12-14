package handler_test

// SCRUM-41: invoices that meet Wet OB art. 35a.

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"go-freelancer/internal/model"
)

var complianceLines = []map[string]any{{"description": "Arbeid", "quantity": 2, "unit_price_cents": 6500}}

func TestInvoice_RefusedWhileRequiredDetailsAreMissing(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	client := createClient(t, mux, token, map[string]any{"name": "Jan de Vries"}) // no address

	rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "line_items": complianceLines,
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for an incomplete invoice, got %d: %s", rr.Code, rr.Body.String())
	}
	missing := decode[struct {
		MissingFields []string `json:"missing_fields"`
	}](t, rr).MissingFields
	for _, field := range []string{"company.address", "company.kvk_number", "company.vat_number", "client.address"} {
		if !slices.Contains(missing, field) {
			t.Errorf("expected %s in missing_fields, got %v", field, missing)
		}
	}

	// A draft may be incomplete: that is what drafts are for
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "status": "DRAFT", "line_items": complianceLines,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("draft: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	draft := decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice

	// ...but it can't be sent until the details are there
	rr = doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draft.ID, token, map[string]any{"status": "SENT"})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sending an incomplete draft: expected 422, got %d: %s", rr.Code, rr.Body.String())
	}

	// A line without a description is refused too
	completeCompany(t, mux, token, "standard")
	complete := createClient(t, mux, token, map[string]any{"name": "Piet", "address_line1": "Dorpsstraat 1"})
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": complete.ID, "line_items": []map[string]any{{"description": " ", "quantity": 1, "unit_price_cents": 100}},
	})
	if rr.Code != http.StatusUnprocessableEntity || !slices.Contains(decode[struct {
		MissingFields []string `json:"missing_fields"`
	}](t, rr).MissingFields, "line_items.description") {
		t.Errorf("line without description: expected 422 with line_items.description, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestInvoice_DraftsAreNumberedWhenSent(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	completeCompany(t, mux, token, "standard")
	client := createClient(t, mux, token, map[string]any{"name": "Jan", "address_line1": "Dorpsstraat 1"})
	create := func(payload map[string]any) (int, model.Invoice) {
		t.Helper()
		payload["client_id"] = client.ID
		payload["line_items"] = complianceLines
		rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, payload)
		return rr.Code, decode[struct {
			Invoice model.Invoice `json:"invoice"`
		}](t, rr).Invoice
	}

	_, draftA := create(map[string]any{"status": "DRAFT"})
	_, draftB := create(map[string]any{"status": "DRAFT"})
	_, sent := create(map[string]any{})
	if draftA.InvoiceNumber != "" || draftB.InvoiceNumber != "" {
		t.Fatalf("drafts must not have a number yet: %q, %q", draftA.InvoiceNumber, draftB.InvoiceNumber)
	}
	if sent.InvoiceNumber != "INV-2026-0001" {
		t.Fatalf("first sent invoice should be number 1 despite two drafts, got %q", sent.InvoiceNumber)
	}

	// Cancelling a draft leaves no gap: the next sent invoice is number 2
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draftA.ID, token, map[string]any{"status": "CANCELLED"}); rr.Code != http.StatusOK {
		t.Fatalf("cancel draft: %d %s", rr.Code, rr.Body.String())
	}
	rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+draftB.ID, token, map[string]any{"status": "SENT"})
	if rr.Code != http.StatusOK {
		t.Fatalf("send draft: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	sentDraft := decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice
	if sentDraft.InvoiceNumber != "INV-2026-0002" {
		t.Errorf("sent draft should get the next number, got %q", sentDraft.InvoiceNumber)
	}

	// The number is saved, not just returned
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/invoices", token, nil)
	for _, inv := range decode[struct {
		Invoices []model.Invoice `json:"invoices"`
	}](t, rr).Invoices {
		if inv.ID == draftB.ID && inv.InvoiceNumber != "INV-2026-0002" {
			t.Errorf("number of the sent draft was not saved: %q", inv.InvoiceNumber)
		}
	}

	// A sent invoice can't become a draft again, and a draft can't pick its own number
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/invoices/"+sent.ID, token, map[string]any{"status": "DRAFT"}); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("sent → draft: expected 422, got %d", rr.Code)
	}
	if code, _ := create(map[string]any{"status": "DRAFT", "invoice_number": "X-1"}); code != http.StatusUnprocessableEntity {
		t.Errorf("draft with a number: expected 422, got %d", code)
	}

	// A huge manual number no longer breaks numbering (it used to overflow next_number)
	if code, inv := create(map[string]any{"invoice_number": "INV-20260000000001"}); code != http.StatusCreated {
		t.Errorf("large manual number: expected 201, got %d (%+v)", code, inv)
	}
	if _, next := create(map[string]any{}); next.InvoiceNumber != "INV-2026-0003" {
		t.Errorf("numbering after a large manual number: expected INV-2026-0003, got %q", next.InvoiceNumber)
	}
}

func TestInvoice_DeliveryDate(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	completeCompany(t, mux, token, "standard")
	client := createClient(t, mux, token, map[string]any{"name": "Jan", "address_line1": "Dorpsstraat 1"})

	rr := doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "issue_date": "2026-11-20", "line_items": complianceLines,
	})
	inv := decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice
	if inv.DeliveryDate != "2026-11-20" {
		t.Errorf("delivery date should default to the invoice date, got %q", inv.DeliveryDate)
	}

	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "issue_date": "2026-11-20", "delivery_date": "2026-11-12", "line_items": complianceLines,
	})
	inv = decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice
	if inv.DeliveryDate != "2026-11-12" {
		t.Errorf("expected the given delivery date, got %q", inv.DeliveryDate)
	}

	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "delivery_date": "12-11-2026", "line_items": complianceLines,
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad delivery date: expected 422, got %d", rr.Code)
	}
}

func TestInvoice_KOR(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	completeCompany(t, mux, token, "kor") // no VAT number
	client := createClient(t, mux, token, map[string]any{"name": "Jan", "address_line1": "Dorpsstraat 1"})

	rr := doJSON(t, mux, http.MethodGet, "/api/v1/settings/company", token, nil)
	if body := rr.Body.String(); !strings.Contains(body, `"vat_scheme":"kor"`) {
		t.Errorf("company settings should return vat_scheme kor: %s", body)
	}

	// It is the same switch as the KOR in the tax profile (tax vault, reports)
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/tax-profile", token, nil)
	if !strings.Contains(rr.Body.String(), `"uses_kor":true`) {
		t.Errorf("choosing the KOR in company settings should set uses_kor in the tax profile: %s", rr.Body.String())
	}

	// No VAT number needed, and no VAT charged
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "line_items": complianceLines,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("KOR invoice without VAT number: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	inv := decode[struct {
		Invoice model.Invoice `json:"invoice"`
	}](t, rr).Invoice
	if !inv.VatExemptKOR || inv.VatRate != 0 || inv.VatAmountCents != 0 || inv.TotalCents != 13000 {
		t.Errorf("KOR invoice should have no VAT: %+v", inv)
	}

	// Asking for VAT under the KOR is refused
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "vat_rate": 21, "line_items": complianceLines,
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("KOR invoice with 21%% VAT: expected 422, got %d: %s", rr.Code, rr.Body.String())
	}

	// Unknown schemes are refused
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/settings/company", token, map[string]any{"vat_scheme": "free"}); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown vat_scheme: expected 422, got %d", rr.Code)
	}

	// Leaving the KOR: a VAT number is required again
	if rr := doJSON(t, mux, http.MethodPatch, "/api/v1/settings/company", token, map[string]any{"vat_scheme": "standard"}); rr.Code != http.StatusOK {
		t.Fatalf("switch to standard: %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, mux, http.MethodPost, "/api/v1/invoices", token, map[string]any{
		"client_id": client.ID, "line_items": complianceLines,
	})
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), "company.vat_number") {
		t.Errorf("standard scheme without VAT number: expected 422 naming company.vat_number, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestInvoice_KORFromTaxProfileShowsInCompanySettings(t *testing.T) {
	mux, _, token, _ := setupTestApp()
	rr := doJSON(t, mux, http.MethodGet, "/api/v1/tax-profile", token, nil)
	profile := decode[struct {
		Profile map[string]any `json:"profile"`
	}](t, rr).Profile
	profile["uses_kor"] = true
	if rr := doJSON(t, mux, http.MethodPut, "/api/v1/tax-profile", token, profile); rr.Code != http.StatusOK {
		t.Fatalf("PUT /tax-profile: %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, mux, http.MethodGet, "/api/v1/settings/company", token, nil)
	if !strings.Contains(rr.Body.String(), `"vat_scheme":"kor"`) {
		t.Errorf("KOR set in the tax profile should show as vat_scheme kor: %s", rr.Body.String())
	}
}
