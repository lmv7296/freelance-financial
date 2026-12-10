package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"go-freelancer/internal/model"
	"go-freelancer/internal/repository"
	"go-freelancer/internal/service"
)

type clientResponse struct {
	Client *model.Client `json:"client"`
}

type invoiceResponse struct {
	Invoice *model.Invoice `json:"invoice"`
}

// decodeJSONBody reads a JSON body of at most 1 MB into dst. It writes the
// 400 response itself and returns false when the body is unusable.
func (h *Handler) decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		h.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	return true
}

// writeClientInvoiceError maps service errors to HTTP responses.
func (h *Handler) writeClientInvoiceError(w http.ResponseWriter, err error, action, companyID string) {
	var validationErr *service.ValidationError
	var stateErr *service.StateError
	switch {
	case errors.As(err, &validationErr):
		h.WriteError(w, http.StatusUnprocessableEntity, validationErr.Error())
	case errors.As(err, &stateErr):
		h.WriteError(w, http.StatusConflict, stateErr.Error())
	case errors.Is(err, repository.ErrClientNotFound):
		h.WriteError(w, http.StatusNotFound, "client not found")
	case errors.Is(err, repository.ErrInvoiceNotFound):
		h.WriteError(w, http.StatusNotFound, "invoice not found")
	default:
		h.logger.Error("failed to "+action, "err", err, "company_id", companyID)
		h.WriteError(w, http.StatusInternalServerError, "failed to "+action)
	}
}

// CreateClient handles POST /api/v1/clients.
func (h *Handler) CreateClient(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var input model.ClientInput
	if !h.decodeJSONBody(w, r, &input) {
		return
	}
	client, err := h.clientInvSvc.CreateClient(r.Context(), user.CompanyID, &input)
	if err != nil {
		h.writeClientInvoiceError(w, err, "create client", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusCreated, clientResponse{Client: client})
}

// UpdateClient handles PATCH /api/v1/clients/{id}. Fields left out stay unchanged.
func (h *Handler) UpdateClient(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var input model.ClientInput
	if !h.decodeJSONBody(w, r, &input) {
		return
	}
	client, err := h.clientInvSvc.UpdateClient(r.Context(), user.CompanyID, r.PathValue("id"), &input)
	if err != nil {
		h.writeClientInvoiceError(w, err, "update client", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusOK, clientResponse{Client: client})
}

// CreateInvoice handles POST /api/v1/invoices.
func (h *Handler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req model.CreateInvoiceRequest
	if !h.decodeJSONBody(w, r, &req) {
		return
	}
	invoice, err := h.clientInvSvc.CreateInvoice(r.Context(), user.CompanyID, &req)
	if err != nil {
		h.writeClientInvoiceError(w, err, "create invoice", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusCreated, invoiceResponse{Invoice: invoice})
}

// UpdateInvoice handles PATCH /api/v1/invoices/{id}. Status, due date and
// payment date can always change; the other fields only on a draft (409 otherwise).
func (h *Handler) UpdateInvoice(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req model.UpdateInvoiceRequest
	if !h.decodeJSONBody(w, r, &req) {
		return
	}
	invoice, err := h.clientInvSvc.UpdateInvoice(r.Context(), user.CompanyID, r.PathValue("id"), &req)
	if err != nil {
		h.writeClientInvoiceError(w, err, "update invoice", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusOK, invoiceResponse{Invoice: invoice})
}

type listClientsResponse struct {
	Clients []*model.Client `json:"clients"`
}

type listInvoicesResponse struct {
	Invoices []*model.Invoice `json:"invoices"`
}

// ListClients handles GET /api/v1/clients.
func (h *Handler) ListClients(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	clients, err := h.expenseSvc.ListClients(r.Context(), user.CompanyID)
	if err != nil {
		h.logger.Error("failed to list clients", "err", err, "company_id", user.CompanyID)
		h.WriteError(w, http.StatusInternalServerError, "failed to list clients")
		return
	}

	if clients == nil {
		clients = []*model.Client{}
	}

	_ = h.WriteJSON(w, http.StatusOK, listClientsResponse{Clients: clients})
}

// ListInvoices handles GET /api/v1/invoices.
func (h *Handler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var clientID *string
	if cid := r.URL.Query().Get("client_id"); cid != "" {
		clientID = &cid
	}

	invoices, err := h.expenseSvc.ListInvoices(r.Context(), user.CompanyID, clientID)
	if err != nil {
		h.logger.Error("failed to list invoices", "err", err, "company_id", user.CompanyID)
		h.WriteError(w, http.StatusInternalServerError, "failed to list invoices")
		return
	}

	if invoices == nil {
		invoices = []*model.Invoice{}
	}

	_ = h.WriteJSON(w, http.StatusOK, listInvoicesResponse{Invoices: invoices})
}

// DeleteInvoice handles DELETE /api/v1/invoices/{id}. Only drafts can be deleted.
func (h *Handler) DeleteInvoice(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	if err := h.clientInvSvc.DeleteInvoice(r.Context(), user.CompanyID, r.PathValue("id")); err != nil {
		h.writeClientInvoiceError(w, err, "delete invoice", user.CompanyID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeFile sends a file as a download.
func (h *Handler) writeFile(w http.ResponseWriter, filename, contentType string, data []byte, inline bool) {
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=\"%s\"; filename*=UTF-8''%s",
		disposition, filename, url.PathEscape(filename)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GetInvoicePDF handles GET /api/v1/invoices/{id}/pdf?lang=nl|en.
func (h *Handler) GetInvoicePDF(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	name, data, err := h.clientInvSvc.InvoicePDF(r.Context(), user.CompanyID, r.PathValue("id"), r.URL.Query().Get("lang"))
	if err != nil {
		h.writeClientInvoiceError(w, err, "create invoice pdf", user.CompanyID)
		return
	}
	h.writeFile(w, name, "application/pdf", data, r.URL.Query().Get("inline") == "1")
}

type shareInvoiceResponse struct {
	URL string `json:"url"`
}

// ShareInvoice handles POST /api/v1/invoices/{id}/share: returns the link the
// client can open without an account (created the first time).
func (h *Handler) ShareInvoice(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	link, err := h.clientInvSvc.ShareInvoice(r.Context(), user.CompanyID, r.PathValue("id"))
	if err != nil {
		h.writeClientInvoiceError(w, err, "create payment link", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusOK, shareInvoiceResponse{URL: link})
}

type sendReminderRequest struct {
	Lang string `json:"lang"`
}

// SendInvoiceReminder handles POST /api/v1/invoices/{id}/reminder.
func (h *Handler) SendInvoiceReminder(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req sendReminderRequest
	if r.ContentLength != 0 && !h.decodeJSONBody(w, r, &req) {
		return
	}
	invoice, err := h.clientInvSvc.SendReminder(r.Context(), user.CompanyID, r.PathValue("id"), req.Lang)
	if err != nil {
		h.writeClientInvoiceError(w, err, "send reminder", user.CompanyID)
		return
	}
	_ = h.WriteJSON(w, http.StatusOK, invoiceResponse{Invoice: invoice})
}

// ExportInvoices handles GET /api/v1/invoices/export?status=&client_id= (CSV).
func (h *Handler) ExportInvoices(w http.ResponseWriter, r *http.Request) {
	user := model.GetUserFromContext(r.Context())
	if user == nil {
		h.WriteError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	q := r.URL.Query()
	name, data, err := h.clientInvSvc.ExportInvoicesCSV(r.Context(), user.CompanyID, service.InvoiceExportFilter{
		Status: q.Get("status"), ClientID: q.Get("client_id"),
	})
	if err != nil {
		h.writeClientInvoiceError(w, err, "export invoices", user.CompanyID)
		return
	}
	h.writeFile(w, name, "text/csv; charset=utf-8", data, false)
}

// GetPublicInvoice handles GET /api/v1/public/invoices/{token}: the client's
// view of one invoice. The token is the only key, so a wrong or revoked one
// is simply "not found".
func (h *Handler) GetPublicInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := h.clientInvSvc.GetPublicInvoice(r.Context(), r.PathValue("token"))
	if err != nil {
		h.writePublicInvoiceError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	_ = h.WriteJSON(w, http.StatusOK, inv)
}

// GetPublicInvoicePDF handles GET /api/v1/public/invoices/{token}/pdf.
func (h *Handler) GetPublicInvoicePDF(w http.ResponseWriter, r *http.Request) {
	name, data, err := h.clientInvSvc.PublicInvoicePDF(r.Context(), r.PathValue("token"), r.URL.Query().Get("lang"))
	if err != nil {
		h.writePublicInvoiceError(w, err)
		return
	}
	w.Header().Set("X-Robots-Tag", "noindex")
	h.writeFile(w, name, "application/pdf", data, r.URL.Query().Get("inline") == "1")
}

func (h *Handler) writePublicInvoiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrInvoiceNotFound) {
		h.WriteError(w, http.StatusNotFound, "invoice not found")
		return
	}
	h.logger.Error("failed to load public invoice", "err", err)
	h.WriteError(w, http.StatusInternalServerError, "failed to load invoice")
}
