package report

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"go-freelancer/internal/model"
)

// InvoiceDocument is everything printed on one invoice PDF.
type InvoiceDocument struct {
	Invoice    *model.Invoice
	Client     *model.Client  // may be nil when the client was removed
	Company    *model.Company // may be nil
	FooterText string         // Settings → Invoices footer
	Lang       string         // "nl" (default) or "en"
}

// InvoiceFileName is the download name, e.g. "Factuur_INV-2026-0001.pdf".
func InvoiceFileName(number, lang string) string {
	prefix := "Factuur"
	if lang == "en" {
		prefix = "Invoice"
	}
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, number)
	if safe == "" {
		safe = "concept"
	}
	return prefix + "_" + safe + ".pdf"
}

// BuildInvoicePDF renders a single invoice with the details a Dutch invoice
// needs: both parties, KvK and VAT numbers, number and dates, lines, VAT and
// how to pay.
func BuildInvoicePDF(doc InvoiceDocument) ([]byte, error) {
	if doc.Invoice == nil {
		return nil, fmt.Errorf("no invoice")
	}
	inv := doc.Invoice
	en := doc.Lang == "en"
	tr := func(nl, eng string) string {
		if en {
			return eng
		}
		return nl
	}
	money := func(cents int64) string { return FormatCurrency(cents, doc.Lang) }

	b := NewPDFBuilder(doc.Company, doc.Lang)
	pdf := b.createPDF()
	pdf.AddPage()

	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	var co model.Company
	if doc.Company != nil {
		co = *doc.Company
	}

	// Logo (top right), same rules as the reports
	startY := pdf.GetY()
	b.drawLogo(pdf, startY)

	// Sender
	pdf.SetXY(15, startY)
	pdf.SetFont("Geist", "B", 14)
	pdf.SetTextColor(27, 37, 89)
	name := str(co.Name)
	if name == "" {
		name = "—"
	}
	pdf.Cell(120, 7, name)
	pdf.Ln(7)
	pdf.SetFont("Geist", "", 9)
	pdf.SetTextColor(71, 85, 105)
	for _, line := range []string{
		str(co.Street),
		strings.TrimSpace(str(co.PostalCode) + "  " + str(co.City)),
		str(co.Email),
		str(co.Phone),
	} {
		if line != "" {
			pdf.Cell(120, 4.5, line)
			pdf.Ln(4.5)
		}
	}

	// Title and status stamp
	pdf.SetY(maxf(pdf.GetY()+6, startY+30))
	pdf.SetFont("Geist", "B", 22)
	pdf.SetTextColor(15, 23, 42)
	pdf.Cell(100, 10, tr("Factuur", "Invoice"))
	if stamp := statusStamp(inv.Status, en); stamp != "" {
		pdf.SetFont("Geist", "B", 11)
		pdf.SetTextColor(220, 38, 38)
		if inv.Status == model.InvoiceStatusPaid {
			pdf.SetTextColor(5, 150, 105)
		}
		pdf.CellFormat(80, 10, stamp, "", 0, "R", false, 0, "")
	}
	pdf.Ln(14)

	// Bill to (left) and invoice details (right)
	blockY := pdf.GetY()
	pdf.SetFont("Geist", "", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.Cell(90, 5, strings.ToUpper(tr("Factuur aan", "Bill to")))
	pdf.Ln(5)
	pdf.SetFont("Geist", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	clientName := inv.ClientName
	if doc.Client != nil && doc.Client.Name != "" {
		clientName = doc.Client.Name
	}
	pdf.Cell(90, 5, clientName)
	pdf.Ln(5)
	pdf.SetFont("Geist", "", 9)
	pdf.SetTextColor(51, 65, 85)
	if c := doc.Client; c != nil {
		var lines []string
		if c.ContactPerson != "" {
			lines = append(lines, tr("t.a.v. ", "Attn. ")+c.ContactPerson)
		}
		lines = append(lines, c.AddressLine1, c.AddressLine2)
		if c.KvkNumber != "" {
			lines = append(lines, "KvK: "+c.KvkNumber)
		}
		if c.VatNumber != "" {
			lines = append(lines, tr("Btw-nr: ", "VAT no: ")+c.VatNumber)
		}
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				pdf.Cell(90, 4.5, l)
				pdf.Ln(4.5)
			}
		}
	}
	leftEnd := pdf.GetY()

	pdf.SetY(blockY)
	details := [][2]string{
		{tr("Factuurnummer", "Invoice number"), inv.InvoiceNumber},
		{tr("Factuurdatum", "Invoice date"), formatDocDate(inv.IssueDate, en)},
		{tr("Vervaldatum", "Due date"), formatDocDate(inv.DueDate, en)},
	}
	if inv.Status == model.InvoiceStatusPaid && inv.PaidAt != nil {
		details = append(details, [2]string{tr("Betaald op", "Paid on"), formatDocDate(*inv.PaidAt, en)})
	}
	for _, d := range details {
		pdf.SetX(115)
		pdf.SetFont("Geist", "", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.Cell(35, 5.5, d[0])
		pdf.SetFont("Geist", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(45, 5.5, d[1], "", 0, "R", false, 0, "")
		pdf.Ln(5.5)
	}
	pdf.SetY(maxf(leftEnd, pdf.GetY()) + 8)

	if inv.Description != "" {
		pdf.SetFont("Geist", "", 9)
		pdf.SetTextColor(51, 65, 85)
		pdf.MultiCell(180, 4.5, inv.Description, "", "L", false)
		pdf.Ln(3)
	}

	// Lines
	cols := []float64{100, 20, 30, 30}
	pdf.SetFillColor(241, 245, 249)
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFont("Geist", "B", 9)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(cols[0], 8, " "+tr("Omschrijving", "Description"), "B", 0, "L", true, 0, "")
	pdf.CellFormat(cols[1], 8, tr("Aantal", "Qty"), "B", 0, "R", true, 0, "")
	pdf.CellFormat(cols[2], 8, tr("Prijs", "Price"), "B", 0, "R", true, 0, "")
	pdf.CellFormat(cols[3], 8, tr("Totaal", "Total")+" ", "B", 1, "R", true, 0, "")
	pdf.SetFont("Geist", "", 9)
	pdf.SetTextColor(15, 23, 42)
	for _, it := range inv.LineItems {
		desc := it.Description
		if desc == "" {
			desc = "—"
		}
		// Wrap long descriptions; the numbers sit on the first line
		lines := pdf.SplitText(desc, cols[0]-2)
		if len(lines) == 0 {
			lines = []string{desc}
		}
		for i, l := range lines {
			// Continuation lines sit closer together than separate rows
			h := 4.5
			if i == 0 {
				h = 6.5
			}
			if i == len(lines)-1 && len(lines) > 1 {
				h = 6
			}
			pdf.CellFormat(cols[0], h, " "+l, "", 0, "L", false, 0, "")
			if i == 0 {
				pdf.CellFormat(cols[1], h, formatQuantity(it.Quantity, en), "", 0, "R", false, 0, "")
				pdf.CellFormat(cols[2], h, money(it.UnitPriceCents), "", 0, "R", false, 0, "")
				pdf.CellFormat(cols[3], h, money(it.TotalCents)+" ", "", 1, "R", false, 0, "")
			} else {
				pdf.Ln(h)
			}
		}
		pdf.Line(15, pdf.GetY(), 195, pdf.GetY())
	}
	pdf.Ln(3)

	// Totals
	totalRow := func(label, value string, bold bool) {
		pdf.SetX(115)
		style := ""
		size := 9.0
		if bold {
			style, size = "B", 11
		}
		pdf.SetFont("Geist", style, size)
		pdf.SetTextColor(15, 23, 42)
		pdf.Cell(45, 6.5, label)
		pdf.CellFormat(35, 6.5, value+" ", "", 1, "R", false, 0, "")
	}
	totalRow(tr("Subtotaal", "Subtotal"), money(inv.SubtotalCents), false)
	totalRow(fmt.Sprintf("%s %s%%", tr("Btw", "VAT"), formatQuantity(inv.VatRate, en)), money(inv.VatAmountCents), false)
	pdf.SetDrawColor(148, 163, 184)
	pdf.Line(115, pdf.GetY()+0.5, 195, pdf.GetY()+0.5)
	pdf.Ln(1.5)
	totalRow(tr("Totaal", "Total"), money(inv.TotalCents), true)
	pdf.Ln(8)

	// How to pay
	if inv.Status != model.InvoiceStatusPaid && inv.Status != model.InvoiceStatusCancelled {
		iban := str(co.IBAN)
		holder := str(co.IBANHolderName)
		if holder == "" {
			holder = name
		}
		var text string
		switch {
		case iban != "" && en:
			text = fmt.Sprintf("Please transfer %s before %s to %s in the name of %s, quoting invoice number %s.",
				money(inv.TotalCents), formatDocDate(inv.DueDate, en), iban, holder, inv.InvoiceNumber)
		case iban != "":
			text = fmt.Sprintf("Wij verzoeken u vriendelijk het bedrag van %s vóór %s over te maken op %s t.n.v. %s, onder vermelding van factuurnummer %s.",
				money(inv.TotalCents), formatDocDate(inv.DueDate, en), iban, holder, inv.InvoiceNumber)
		case en:
			text = fmt.Sprintf("Please pay %s before %s, quoting invoice number %s.",
				money(inv.TotalCents), formatDocDate(inv.DueDate, en), inv.InvoiceNumber)
		default:
			text = fmt.Sprintf("Wij verzoeken u vriendelijk het bedrag van %s vóór %s te voldoen, onder vermelding van factuurnummer %s.",
				money(inv.TotalCents), formatDocDate(inv.DueDate, en), inv.InvoiceNumber)
		}
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(226, 232, 240)
		pdf.SetFont("Geist", "", 9)
		pdf.SetTextColor(51, 65, 85)
		pdf.MultiCell(180, 5, text, "1", "L", true)
		pdf.Ln(4)
	}

	if f := strings.TrimSpace(doc.FooterText); f != "" {
		pdf.SetFont("Geist", "", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.MultiCell(180, 4.5, f, "", "L", false)
		pdf.Ln(3)
	}

	// Registration details at the bottom of the page
	var reg []string
	if v := str(co.KVKNumber); v != "" {
		reg = append(reg, "KvK "+v)
	}
	if v := str(co.VATNumber); v != "" {
		reg = append(reg, tr("Btw ", "VAT ")+v)
	}
	if v := str(co.IBAN); v != "" {
		reg = append(reg, "IBAN "+v)
	}
	if len(reg) > 0 {
		if pdf.GetY() < 262 {
			pdf.SetY(262)
		}
		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(15, pdf.GetY(), 195, pdf.GetY())
		pdf.Ln(2)
		pdf.SetFont("Geist", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(180, 5, strings.Join(reg, "   ·   "), "", 1, "C", false, 0, "")
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("render invoice pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func statusStamp(status string, en bool) string {
	switch status {
	case model.InvoiceStatusDraft:
		if en {
			return "DRAFT"
		}
		return "CONCEPT"
	case model.InvoiceStatusCancelled:
		if en {
			return "CANCELLED"
		}
		return "GEANNULEERD"
	case model.InvoiceStatusPaid:
		if en {
			return "PAID"
		}
		return "BETAALD"
	}
	return ""
}

var dutchMonths = []string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// formatDocDate turns YYYY-MM-DD into "2 november 2026" / "2 November 2026".
func formatDocDate(value string, en bool) string {
	t, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	if en {
		return t.Format("2 January 2006")
	}
	return fmt.Sprintf("%d %s %d", t.Day(), dutchMonths[t.Month()-1], t.Year())
}

// formatQuantity prints 2 as "2" and 1.5 as "1,5" (NL) or "1.5" (EN).
func formatQuantity(q float64, en bool) string {
	s := strconv.FormatFloat(q, 'f', -1, 64)
	if !en {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// drawLogo puts the company logo top right, if there is a PNG/JPEG on disk.
func (b *PDFBuilder) drawLogo(pdf *fpdf.Fpdf, y float64) bool {
	return drawCompanyLogo(pdf, b.company, y)
}
