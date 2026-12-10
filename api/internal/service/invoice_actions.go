package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go-freelancer/internal/model"
	"go-freelancer/internal/repository"
	"go-freelancer/internal/service/report"
)

// reminderCooldown stops a double click (or an impatient user) from sending
// the client the same reminder twice in a row.
const reminderCooldown = 10 * time.Minute

// InvoiceExportFilter narrows the CSV export. Status is one of DRAFT, SENT,
// PAID, CANCELLED or OVERDUE (sent and past its due date); empty means all.
type InvoiceExportFilter struct {
	Status   string
	ClientID string
}

// frontendURL is where the app (and the client's /pay page) is served.
func frontendURL() string {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/")
	if u == "" {
		u = "http://localhost:3000"
	}
	return u
}

func normalizeLang(lang string) string {
	if strings.ToLower(strings.TrimSpace(lang)) == "en" {
		return "en"
	}
	return "nl"
}

// ---------- PDF ----------

func (s *clientInvoiceService) InvoicePDF(ctx context.Context, companyID, invoiceID, lang string) (string, []byte, error) {
	invoice, err := s.clientRepo.GetInvoiceByID(ctx, companyID, invoiceID)
	if err != nil {
		return "", nil, err
	}
	return s.renderPDF(ctx, invoice, normalizeLang(lang))
}

func (s *clientInvoiceService) PublicInvoicePDF(ctx context.Context, token, lang string) (string, []byte, error) {
	invoice, err := s.publicInvoice(ctx, token)
	if err != nil {
		return "", nil, err
	}
	return s.renderPDF(ctx, invoice, normalizeLang(lang))
}

func (s *clientInvoiceService) renderPDF(ctx context.Context, invoice *model.Invoice, lang string) (string, []byte, error) {
	company, err := s.companyRepo.GetByID(ctx, invoice.CompanyID)
	if err != nil {
		return "", nil, fmt.Errorf("get company: %w", err)
	}
	var client *model.Client
	if invoice.ClientID != "" {
		client, err = s.clientRepo.GetClientByID(ctx, invoice.CompanyID, invoice.ClientID)
		if err != nil && !errors.Is(err, repository.ErrClientNotFound) {
			return "", nil, fmt.Errorf("get client: %w", err)
		}
	}
	var footer string
	if defaults, err := s.settingsRepo.GetInvoiceDefaults(ctx, invoice.CompanyID); err == nil && defaults.FooterText != nil {
		footer = *defaults.FooterText
	}
	data, err := report.BuildInvoicePDF(report.InvoiceDocument{
		Invoice: invoice, Client: client, Company: company, FooterText: footer, Lang: lang,
	})
	if err != nil {
		return "", nil, err
	}
	return report.InvoiceFileName(invoice.InvoiceNumber, lang), data, nil
}

// ---------- Payment link ----------

func (s *clientInvoiceService) ShareInvoice(ctx context.Context, companyID, invoiceID string) (string, error) {
	invoice, err := s.clientRepo.GetInvoiceByID(ctx, companyID, invoiceID)
	if err != nil {
		return "", err
	}
	token, err := s.ensurePublicToken(ctx, invoice)
	if err != nil {
		return "", err
	}
	return frontendURL() + "/pay/" + token, nil
}

// ensurePublicToken returns the invoice's link token, creating it the first
// time. Drafts and cancelled invoices get no link: the client shouldn't pay those.
func (s *clientInvoiceService) ensurePublicToken(ctx context.Context, invoice *model.Invoice) (string, error) {
	if invoice.Status == model.InvoiceStatusDraft || invoice.Status == model.InvoiceStatusCancelled {
		return "", &StateError{Err: ErrInvoiceNotShareable}
	}
	if invoice.PublicToken != "" {
		return invoice.PublicToken, nil
	}
	// 24 random bytes: not guessable, so the link itself is the key
	token := generateSecureID(24)
	if err := s.clientRepo.SetInvoicePublicToken(ctx, invoice.CompanyID, invoice.ID, token); err != nil {
		return "", err
	}
	invoice.PublicToken = token
	return token, nil
}

// publicInvoice looks up an invoice by its link. A link stops working once the
// invoice is cancelled.
func (s *clientInvoiceService) publicInvoice(ctx context.Context, token string) (*model.Invoice, error) {
	token = strings.TrimSpace(token)
	if len(token) < 32 {
		return nil, repository.ErrInvoiceNotFound
	}
	invoice, err := s.clientRepo.GetInvoiceByPublicToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if invoice.Status == model.InvoiceStatusDraft || invoice.Status == model.InvoiceStatusCancelled {
		return nil, repository.ErrInvoiceNotFound
	}
	return invoice, nil
}

func (s *clientInvoiceService) GetPublicInvoice(ctx context.Context, token string) (*model.PublicInvoice, error) {
	invoice, err := s.publicInvoice(ctx, token)
	if err != nil {
		return nil, err
	}
	company, err := s.companyRepo.GetByID(ctx, invoice.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("get company: %w", err)
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	result := &model.PublicInvoice{
		Invoice: invoice,
		Company: model.PublicInvoiceCompany{
			Name:           str(company.Name),
			Street:         str(company.Street),
			PostalCode:     str(company.PostalCode),
			City:           str(company.City),
			Email:          str(company.Email),
			Phone:          str(company.Phone),
			KvkNumber:      str(company.KVKNumber),
			VatNumber:      str(company.VATNumber),
			IBAN:           str(company.IBAN),
			IBANHolderName: str(company.IBANHolderName),
		},
		Client:           model.PublicInvoiceClient{Name: invoice.ClientName},
		PaymentReference: invoice.InvoiceNumber,
	}
	if result.Company.IBANHolderName == "" {
		result.Company.IBANHolderName = result.Company.Name
	}
	if invoice.ClientID != "" {
		if c, err := s.clientRepo.GetClientByID(ctx, invoice.CompanyID, invoice.ClientID); err == nil {
			result.Client = model.PublicInvoiceClient{
				Name:          c.Name,
				ContactPerson: c.ContactPerson,
				AddressLine1:  c.AddressLine1,
				AddressLine2:  c.AddressLine2,
				VatNumber:     c.VatNumber,
			}
		}
	}
	return result, nil
}

// ---------- Reminder ----------

func (s *clientInvoiceService) SendReminder(ctx context.Context, companyID, invoiceID, lang string) (*model.Invoice, error) {
	invoice, err := s.sendReminder(ctx, companyID, invoiceID, normalizeLang(lang))
	return invoice, asInvoiceInputError(err)
}

func (s *clientInvoiceService) sendReminder(ctx context.Context, companyID, invoiceID, lang string) (*model.Invoice, error) {
	invoice, err := s.clientRepo.GetInvoiceByID(ctx, companyID, invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice.Status != model.InvoiceStatusSent {
		return nil, ErrInvoiceNotRemindable
	}
	if invoice.LastRemindedAt != nil && s.now().Sub(*invoice.LastRemindedAt) < reminderCooldown {
		return nil, ErrReminderTooSoon
	}
	client, err := s.clientRepo.GetClientByID(ctx, companyID, invoice.ClientID)
	if err != nil {
		if errors.Is(err, repository.ErrClientNotFound) {
			return nil, ErrClientHasNoEmail
		}
		return nil, err
	}
	if strings.TrimSpace(client.Email) == "" {
		return nil, ErrClientHasNoEmail
	}

	token, err := s.ensurePublicToken(ctx, invoice)
	if err != nil {
		return nil, err
	}
	filename, pdf, err := s.renderPDF(ctx, invoice, lang)
	if err != nil {
		return nil, err
	}
	company, err := s.companyRepo.GetByID(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("get company: %w", err)
	}

	content := InvoiceReminderContent{
		Lang:          lang,
		ClientName:    firstNonEmpty(client.ContactPerson, client.Name),
		CompanyName:   derefOr(company.Name, ""),
		InvoiceNumber: invoice.InvoiceNumber,
		Amount:        report.FormatCurrency(invoice.TotalCents, lang),
		DueDate:       invoice.DueDate,
		Overdue:       invoice.DueDate != "" && invoice.DueDate < s.today().Format(time.DateOnly),
		Link:          frontendURL() + "/pay/" + token,
		IBAN:          derefOr(company.IBAN, ""),
		IBANHolder:    firstNonEmpty(derefOr(company.IBANHolderName, ""), derefOr(company.Name, "")),
	}
	err = s.email.SendEmail(ctx, EmailMessage{
		To:       client.Email,
		ReplyTo:  derefOr(company.Email, ""),
		Subject:  content.Subject(),
		BodyHTML: content.HTML(),
		BodyText: content.Text(),
		Attachments: []EmailAttachment{
			{Filename: filename, ContentType: "application/pdf", Data: pdf},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("send reminder: %w", err)
	}

	now := s.now().UTC()
	if err := s.clientRepo.SetInvoiceRemindedAt(ctx, companyID, invoiceID, now); err != nil {
		return nil, err
	}
	invoice.LastRemindedAt = &now
	return invoice, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func derefOr(p *string, fallback string) string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return fallback
	}
	return strings.TrimSpace(*p)
}

// ---------- CSV export ----------

var exportStatusLabels = map[string]string{
	model.InvoiceStatusDraft:     "Concept",
	model.InvoiceStatusSent:      "Openstaand",
	model.InvoiceStatusPaid:      "Betaald",
	model.InvoiceStatusCancelled: "Geannuleerd",
	"OVERDUE":                    "Verlopen",
}

func (s *clientInvoiceService) ExportInvoicesCSV(ctx context.Context, companyID string, filter InvoiceExportFilter) (string, []byte, error) {
	status := strings.ToUpper(strings.TrimSpace(filter.Status))
	if _, ok := exportStatusLabels[status]; status != "" && !ok {
		return "", nil, &ValidationError{Err: errors.New("status must be one of: DRAFT, SENT, PAID, CANCELLED, OVERDUE")}
	}
	var clientID *string
	if filter.ClientID != "" {
		clientID = &filter.ClientID
	}
	invoices, err := s.clientRepo.ListInvoices(ctx, companyID, clientID)
	if err != nil {
		return "", nil, fmt.Errorf("list invoices: %w", err)
	}
	today := s.today().Format(time.DateOnly)
	isOverdue := func(inv *model.Invoice) bool {
		return inv.Status == model.InvoiceStatusSent && inv.DueDate != "" && inv.DueDate < today
	}

	var buf bytes.Buffer
	// BOM + semicolons: Excel with Dutch settings opens it straight into columns
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{
		"Factuurnummer", "Klant", "Factuurdatum", "Vervaldatum", "Status", "Betaald op",
		"Omschrijving", "Bedrag excl. btw", "Btw %", "Btw-bedrag", "Totaal incl. btw", "Valuta", "Betaalmethode",
	})
	for _, inv := range invoices {
		label := exportStatusLabels[inv.Status]
		if isOverdue(inv) {
			label = exportStatusLabels["OVERDUE"]
		}
		switch {
		case status == "":
		case status == "OVERDUE" && !isOverdue(inv):
			continue
		case status == model.InvoiceStatusSent && isOverdue(inv):
			// "Pending" in the app excludes overdue ones
			continue
		case status != "OVERDUE" && inv.Status != status:
			continue
		}
		paidAt := ""
		if inv.PaidAt != nil {
			paidAt = *inv.PaidAt
		}
		_ = w.Write([]string{
			csvSafe(inv.InvoiceNumber), csvSafe(inv.ClientName), inv.IssueDate, inv.DueDate, label, paidAt,
			csvSafe(inv.Description),
			centsDecimal(inv.SubtotalCents), strings.Replace(strconv.FormatFloat(inv.VatRate, 'f', -1, 64), ".", ",", 1),
			centsDecimal(inv.VatAmountCents), centsDecimal(inv.TotalCents), inv.Currency, csvSafe(inv.PaymentMethod),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", nil, fmt.Errorf("write csv: %w", err)
	}
	name := "facturen_" + today
	if status != "" {
		name += "_" + strings.ToLower(exportStatusLabels[status])
	}
	return name + ".csv", buf.Bytes(), nil
}

// centsDecimal prints 123456 as "1234,56" (Dutch decimal comma, no grouping).
func centsDecimal(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d,%02d", sign, cents/100, cents%100)
}

// csvSafe stops spreadsheet apps from running a cell as a formula
// (a client named "=HYPERLINK(...)" would otherwise be one).
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}
