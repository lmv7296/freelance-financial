package service

import (
	"fmt"
	"html"
	"strings"
	"time"
)

// InvoiceReminderContent fills the payment reminder sent to a client.
type InvoiceReminderContent struct {
	Lang          string // "nl" or "en"
	ClientName    string
	CompanyName   string
	InvoiceNumber string
	Amount        string // already formatted, e.g. "€ 211,75"
	DueDate       string // YYYY-MM-DD
	Overdue       bool
	Link          string // the /pay page
	IBAN          string
	IBANHolder    string
}

func (c InvoiceReminderContent) en() bool { return c.Lang == "en" }

func (c InvoiceReminderContent) dueDate() string {
	t, err := time.Parse(time.DateOnly, c.DueDate)
	if err != nil {
		return c.DueDate
	}
	if c.en() {
		return t.Format("2 January 2006")
	}
	months := []string{"januari", "februari", "maart", "april", "mei", "juni",
		"juli", "augustus", "september", "oktober", "november", "december"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

func (c InvoiceReminderContent) Subject() string {
	if c.en() {
		return fmt.Sprintf("Payment reminder: invoice %s from %s", c.InvoiceNumber, c.CompanyName)
	}
	return fmt.Sprintf("Herinnering: factuur %s van %s", c.InvoiceNumber, c.CompanyName)
}

// paragraphs is the body as plain sentences, shared by the text and HTML versions.
func (c InvoiceReminderContent) paragraphs() (greeting string, body []string, closing string) {
	name := c.ClientName
	if c.en() {
		greeting = "Dear " + name + ","
		if name == "" {
			greeting = "Hello,"
		}
		if c.Overdue {
			body = append(body, fmt.Sprintf("According to our records, invoice %s for %s was due on %s and has not been paid yet.", c.InvoiceNumber, c.Amount, c.dueDate()))
		} else {
			body = append(body, fmt.Sprintf("A friendly reminder that invoice %s for %s is due on %s.", c.InvoiceNumber, c.Amount, c.dueDate()))
		}
		if c.IBAN != "" {
			body = append(body, fmt.Sprintf("Please transfer the amount to %s in the name of %s, quoting %s.", c.IBAN, c.IBANHolder, c.InvoiceNumber))
		}
		body = append(body, "You can view and download the invoice here: "+c.Link)
		body = append(body, "If you have already paid, please disregard this message.")
		closing = "Kind regards,\n" + c.CompanyName
		return
	}
	greeting = "Beste " + name + ","
	if name == "" {
		greeting = "Goedendag,"
	}
	if c.Overdue {
		body = append(body, fmt.Sprintf("Volgens onze administratie is factuur %s van %s, met vervaldatum %s, nog niet betaald.", c.InvoiceNumber, c.Amount, c.dueDate()))
	} else {
		body = append(body, fmt.Sprintf("Een vriendelijke herinnering dat factuur %s van %s uiterlijk %s betaald moet zijn.", c.InvoiceNumber, c.Amount, c.dueDate()))
	}
	if c.IBAN != "" {
		body = append(body, fmt.Sprintf("U kunt het bedrag overmaken op %s t.n.v. %s, onder vermelding van %s.", c.IBAN, c.IBANHolder, c.InvoiceNumber))
	}
	body = append(body, "De factuur bekijken en downloaden kan hier: "+c.Link)
	body = append(body, "Heeft u al betaald? Dan kunt u dit bericht als niet verzonden beschouwen.")
	closing = "Met vriendelijke groet,\n" + c.CompanyName
	return
}

func (c InvoiceReminderContent) Text() string {
	greeting, body, closing := c.paragraphs()
	return greeting + "\n\n" + strings.Join(body, "\n\n") + "\n\n" + closing + "\n"
}

func (c InvoiceReminderContent) HTML() string {
	greeting, body, closing := c.paragraphs()
	var b strings.Builder
	esc := html.EscapeString
	button := "Factuur bekijken"
	if c.en() {
		button = "View invoice"
	}
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0"></head>`)
	b.WriteString(`<body style="margin:0;padding:0;background:#f8fafc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#1e293b;">`)
	b.WriteString(`<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="padding:32px 16px;"><tr><td align="center">`)
	b.WriteString(`<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:540px;background:#ffffff;border:1px solid #e2e8f0;border-radius:12px;"><tr><td style="padding:28px 28px 24px;font-size:15px;line-height:1.6;">`)
	fmt.Fprintf(&b, `<p style="margin:0 0 16px;">%s</p>`, esc(greeting))
	for _, p := range body {
		if strings.HasSuffix(p, c.Link) {
			// The link gets a button instead of a raw URL
			fmt.Fprintf(&b, `<p style="margin:24px 0;"><a href="%s" style="display:inline-block;background:#1b2559;color:#ffffff;text-decoration:none;font-weight:600;padding:12px 20px;border-radius:8px;">%s</a></p>`, esc(c.Link), esc(button))
			continue
		}
		fmt.Fprintf(&b, `<p style="margin:0 0 16px;">%s</p>`, esc(p))
	}
	fmt.Fprintf(&b, `<p style="margin:0;">%s</p>`, strings.ReplaceAll(esc(closing), "\n", "<br>"))
	b.WriteString(`</td></tr></table></td></tr></table></body></html>`)
	return b.String()
}
