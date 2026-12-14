package service

import (
	"fmt"
	"html"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Amsterdam also on servers without zoneinfo
)

// accountEmail is a short security email: a heading, a few lines of text, an
// optional button and a notice. Text is escaped when it is put in the HTML.
type accountEmail struct {
	Subject    string
	Heading    string
	Lines      []string
	ButtonText string
	ButtonLink string
	Notice     string
}

func (e accountEmail) message(to string) EmailMessage {
	return EmailMessage{To: to, Subject: e.Subject, BodyHTML: e.html(), BodyText: e.text()}
}

func (e accountEmail) html() string {
	var b strings.Builder
	for _, line := range e.Lines {
		fmt.Fprintf(&b, `<p style="font-size: 15px; line-height: 24px; color: #475569; margin: 0 0 16px 0;">%s</p>`, html.EscapeString(line))
	}
	if e.ButtonLink != "" {
		link := html.EscapeString(e.ButtonLink)
		fmt.Fprintf(&b, `<table role="presentation" border="0" cellspacing="0" cellpadding="0" style="margin: 28px 0;"><tr><td align="center" style="border-radius: 8px; background-color: #2563eb;"><a href="%s" target="_blank" style="display: inline-block; padding: 14px 28px; font-size: 15px; font-weight: 600; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #2563eb;">%s &rarr;</a></td></tr></table>`, link, html.EscapeString(e.ButtonText))
		fmt.Fprintf(&b, `<p style="font-size: 13px; line-height: 20px; color: #94a3b8; margin: 0 0 16px 0;">Werkt de knop niet? Kopieer en plak deze link in je browser:<br><a href="%s" style="color: #2563eb; word-break: break-all; text-decoration: underline;">%s</a></p>`, link, link)
	}
	if e.Notice != "" {
		fmt.Fprintf(&b, `<div style="background-color: #f8fafc; border-radius: 8px; border: 1px solid #e2e8f0; padding: 14px 16px; margin: 24px 0 0 0;"><p style="font-size: 13px; line-height: 20px; color: #64748b; margin: 0;">🔒 %s</p></div>`, html.EscapeString(e.Notice))
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="nl">
<head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0"><title>%s</title></head>
<body style="margin: 0; padding: 0; background-color: #f8fafc; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; color: #1e293b;">
  <table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #f8fafc; padding: 40px 16px;"><tr><td align="center">
    <table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="max-width: 540px; background-color: #ffffff; border-radius: 12px; border: 1px solid #e2e8f0; overflow: hidden;">
      <tr><td style="padding: 32px 32px 24px 32px; border-bottom: 1px solid #f1f5f9;">
        <span style="display: inline-block; background-color: #2563eb; width: 36px; height: 36px; border-radius: 8px; text-align: center; color: #ffffff; font-weight: bold; font-size: 20px; line-height: 36px;">F</span>
        <span style="padding-left: 12px; font-size: 20px; font-weight: 700; color: #0f172a;">FreelanceFin</span>
      </td></tr>
      <tr><td style="padding: 32px 32px 24px 32px;">
        <h1 style="font-size: 22px; font-weight: 700; color: #0f172a; margin: 0 0 16px 0;">%s</h1>
        %s
      </td></tr>
      <tr><td style="padding: 24px 32px; background-color: #f8fafc; border-top: 1px solid #f1f5f9; text-align: center;">
        <p style="font-size: 12px; color: #94a3b8; margin: 0;">&copy; %d FreelanceFin</p>
      </td></tr>
    </table>
  </td></tr></table>
</body>
</html>`, html.EscapeString(e.Subject), html.EscapeString(e.Heading), b.String(), time.Now().Year())
}

func (e accountEmail) text() string {
	var b strings.Builder
	b.WriteString("Hallo,\n\n")
	for _, line := range e.Lines {
		b.WriteString(line + "\n\n")
	}
	if e.ButtonLink != "" {
		fmt.Fprintf(&b, "%s:\n%s\n\n", e.ButtonText, e.ButtonLink)
	}
	if e.Notice != "" {
		b.WriteString(e.Notice + "\n\n")
	}
	b.WriteString("Met vriendelijke groet,\nHet FreelanceFin Team\n")
	return b.String()
}

// frontendURL is where links in emails point to.
func frontendURL() string {
	u := os.Getenv("FRONTEND_URL")
	if u == "" {
		u = "http://localhost:3000"
	}
	return strings.TrimRight(u, "/")
}

// supportEmail is who to contact when someone else changed your account.
func supportEmail() string {
	if s := os.Getenv("SUPPORT_EMAIL"); s != "" {
		return s
	}
	return "support@freelancefin.nl"
}

// dutchTime formats a moment as Dutch local time, e.g. "14-12-2026 om 18:05".
func dutchTime(t time.Time) string {
	if loc, err := time.LoadLocation("Europe/Amsterdam"); err == nil {
		t = t.In(loc)
	}
	return t.Format("02-01-2006") + " om " + t.Format("15:04")
}

func passwordResetEmail(link string) accountEmail {
	return accountEmail{
		Subject:    "Stel een nieuw wachtwoord in voor FreelanceFin",
		Heading:    "Nieuw wachtwoord instellen",
		Lines:      []string{"Je hebt gevraagd om een nieuw wachtwoord voor je FreelanceFin-account. Klik op de knop om een nieuw wachtwoord te kiezen."},
		ButtonText: "Nieuw wachtwoord instellen",
		ButtonLink: link,
		Notice:     "Deze link is 1 uur geldig en werkt één keer. Heb je dit niet zelf aangevraagd? Dan kun je deze e-mail negeren; je wachtwoord blijft hetzelfde.",
	}
}

func passwordChangedEmail(email string, at time.Time) accountEmail {
	return accountEmail{
		Subject: "Je wachtwoord is gewijzigd",
		Heading: "Je wachtwoord is gewijzigd",
		Lines: []string{
			fmt.Sprintf("Het wachtwoord van je FreelanceFin-account (%s) is gewijzigd op %s. Je bent op je andere apparaten uitgelogd.", email, dutchTime(at)),
			"Was jij dit niet? Stel dan direct een nieuw wachtwoord in via de knop hieronder, en laat het ons weten via " + supportEmail() + ".",
		},
		ButtonText: "Nieuw wachtwoord instellen",
		ButtonLink: frontendURL() + "/forgot-password",
		Notice:     "Was jij dit wel? Dan hoef je niets te doen.",
	}
}

func emailChangedEmail(oldEmail, newEmail string, at time.Time) accountEmail {
	return accountEmail{
		Subject: "Het e-mailadres van je account is gewijzigd",
		Heading: "Je e-mailadres is gewijzigd",
		Lines: []string{
			fmt.Sprintf("Het e-mailadres van je FreelanceFin-account is op %s gewijzigd van %s naar %s. Je logt voortaan in met het nieuwe adres.", dutchTime(at), oldEmail, newEmail),
			"Was jij dit niet? Neem dan direct contact met ons op via " + supportEmail() + ". Je kunt met dit adres niet meer inloggen, dus wij helpen je je account terug te krijgen.",
		},
		Notice: "Was jij dit wel? Dan hoef je niets te doen. Deze e-mail sturen we naar je oude adres, zodat je altijd weet wanneer je inloggegevens veranderen.",
	}
}
