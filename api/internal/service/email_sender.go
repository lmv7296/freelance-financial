package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"

	"github.com/resend/resend-go/v4"
)

// EmailAttachment represents an attachment sent with an email.
type EmailAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// EmailMessage contains fields for sending an email.
type EmailMessage struct {
	To          string
	ReplyTo     string // optional: where the recipient's reply goes (e.g. the freelancer)
	Subject     string
	BodyHTML    string
	BodyText    string
	Attachments []EmailAttachment
}

// EmailSender defines the interface for delivering emails (verification, accountant exports, reminders).
type EmailSender interface {
	SendEmail(ctx context.Context, msg EmailMessage) error
}

// LoggingEmailSender logs emails in development/staging and acts as fallback.
type LoggingEmailSender struct {
	logger *slog.Logger
}

func NewLoggingEmailSender(logger *slog.Logger) *LoggingEmailSender {
	return &LoggingEmailSender{logger: logger}
}

func (s *LoggingEmailSender) SendEmail(ctx context.Context, msg EmailMessage) error {
	s.logger.Info("📧 [EMAIL DISPATCH]",
		slog.String("to", msg.To),
		slog.String("subject", msg.Subject),
		slog.String("content", msg.BodyText),
		slog.Int("attachments_count", len(msg.Attachments)),
	)
	return nil
}

// ResendEmailSender delivers emails via official Resend Go SDK (github.com/resend/resend-go/v4).
type ResendEmailSender struct {
	client *resend.Client
	from   string
	logger *slog.Logger
}

func NewResendEmailSender(apiKey, from string, logger *slog.Logger) *ResendEmailSender {
	if from == "" {
		from = "FreelanceFin <onboarding@resend.dev>"
	}
	return &ResendEmailSender{
		client: resend.NewClient(apiKey),
		from:   from,
		logger: logger,
	}
}

func (s *ResendEmailSender) SendEmail(ctx context.Context, msg EmailMessage) error {
	params := &resend.SendEmailRequest{
		From:    s.from,
		To:      []string{msg.To},
		Subject: msg.Subject,
		Text:    msg.BodyText,
		Html:    msg.BodyHTML,
	}
	if msg.ReplyTo != "" {
		params.ReplyTo = msg.ReplyTo
	}

	for _, a := range msg.Attachments {
		params.Attachments = append(params.Attachments, &resend.Attachment{
			Filename: a.Filename,
			Content:  a.Data,
		})
	}

	sent, err := s.client.Emails.SendWithContext(ctx, params)
	if err != nil {
		s.logger.Error("failed to dispatch email via Resend", "err", err, "to", msg.To)
		return fmt.Errorf("resend send: %w", err)
	}

	s.logger.Info("email successfully dispatched via Resend", "to", msg.To, "id", sent.Id)
	return nil
}

// SMTPEmailSender delivers emails via standard SMTP (Sendgrid, Postmark, AWS SES, Mailgun, Mailtrap).
type SMTPEmailSender struct {
	host     string
	port     string
	username string
	password string
	from     string
	logger   *slog.Logger
}

func NewSMTPEmailSender(host, port, username, password, from string, logger *slog.Logger) *SMTPEmailSender {
	if from == "" {
		from = "no-reply@freelancefin.nl"
	}
	return &SMTPEmailSender{
		host:     host,
		port:     port,
		username: username,
		password: password,
		from:     from,
		logger:   logger,
	}
}

func (s *SMTPEmailSender) SendEmail(ctx context.Context, msg EmailMessage) error {
	addr := s.host + ":" + s.port
	var auth smtp.Auth
	if s.username != "" || s.password != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}

	rawMsg := buildMIMEMessage(s.from, msg)

	err := smtp.SendMail(addr, auth, smtpEnvelopeAddress(s.from), []string{msg.To}, rawMsg)
	if err != nil {
		s.logger.Error("failed to dispatch email via SMTP", "err", err, "to", msg.To)
		return fmt.Errorf("smtp send: %w", err)
	}

	s.logger.Info("email successfully dispatched via SMTP", "to", msg.To, "subject", msg.Subject)
	return nil
}

// NewDefaultEmailSender chooses the sender based on environment variables:
// 1. RESEND_API_KEY -> ResendEmailSender
// 2. SMTP_HOST -> SMTPEmailSender
// 3. Fallback -> LoggingEmailSender (prints link directly in dev console)
func NewDefaultEmailSender(logger *slog.Logger) EmailSender {
	fromEmail := os.Getenv("EMAIL_FROM")

	if resendKey := strings.TrimSpace(os.Getenv("RESEND_API_KEY")); resendKey != "" {
		logger.Info("configured email service: Resend")
		return NewResendEmailSender(resendKey, fromEmail, logger)
	}

	if smtpHost := strings.TrimSpace(os.Getenv("SMTP_HOST")); smtpHost != "" {
		smtpPort := os.Getenv("SMTP_PORT")
		if smtpPort == "" {
			smtpPort = "587"
		}
		logger.Info("configured email service: SMTP", "host", smtpHost, "port", smtpPort)
		return NewSMTPEmailSender(
			smtpHost,
			smtpPort,
			os.Getenv("SMTP_USER"),
			os.Getenv("SMTP_PASSWORD"),
			fromEmail,
			logger,
		)
	}

	logger.Info("no external email service credentials found (RESEND_API_KEY or SMTP_HOST); using LoggingEmailSender (dev console)")
	return NewLoggingEmailSender(logger)
}

// smtpEnvelopeAddress takes the bare address out of "Name <addr>".
func smtpEnvelopeAddress(from string) string {
	if addr, err := mail.ParseAddress(from); err == nil {
		return addr.Address
	}
	return from
}

// headerSafe drops line breaks, so a value can't add extra mail headers.
func headerSafe(v string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(v)
}

// buildMIMEMessage writes an email with HTML and text bodies and, when there
// are any, attachments, as one multipart/mixed message.
func buildMIMEMessage(from string, msg EmailMessage) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", headerSafe(from))
	fmt.Fprintf(&b, "To: %s\r\n", headerSafe(msg.To))
	if msg.ReplyTo != "" {
		fmt.Fprintf(&b, "Reply-To: %s\r\n", headerSafe(msg.ReplyTo))
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", headerSafe(msg.Subject)))
	b.WriteString("MIME-Version: 1.0\r\n")

	outer := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", outer.Boundary())

	// The message body: text and HTML alternatives
	var alt bytes.Buffer
	altWriter := multipart.NewWriter(&alt)
	for _, part := range []struct{ ctype, body string }{
		{"text/plain; charset=UTF-8", msg.BodyText},
		{"text/html; charset=UTF-8", msg.BodyHTML},
	} {
		if part.body == "" {
			continue
		}
		w, _ := altWriter.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.ctype},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		qp := quotedprintable.NewWriter(w)
		_, _ = qp.Write([]byte(part.body))
		_ = qp.Close()
	}
	_ = altWriter.Close()
	bodyPart, _ := outer.CreatePart(textproto.MIMEHeader{
		"Content-Type": {fmt.Sprintf("multipart/alternative; boundary=%q", altWriter.Boundary())},
	})
	_, _ = bodyPart.Write(alt.Bytes())

	for _, a := range msg.Attachments {
		ctype := a.ContentType
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", headerSafe(a.Filename))
		w, _ := outer.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {fmt.Sprintf("%s; name=%q", ctype, name)},
			"Content-Disposition":       {fmt.Sprintf("attachment; filename=%q", name)},
			"Content-Transfer-Encoding": {"base64"},
		})
		enc := base64.StdEncoding.EncodeToString(a.Data)
		for len(enc) > 76 {
			_, _ = w.Write([]byte(enc[:76] + "\r\n"))
			enc = enc[76:]
		}
		_, _ = w.Write([]byte(enc + "\r\n"))
	}
	_ = outer.Close()
	return b.Bytes()
}
