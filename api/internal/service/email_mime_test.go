package service

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestBuildMIMEMessage(t *testing.T) {
	raw := buildMIMEMessage("Freelance <no-reply@example.nl>", EmailMessage{
		To:       "jan@example.nl",
		ReplyTo:  "piet@example.nl\r\nBcc: evil@example.com",
		Subject:  "Herinnering: factuur INV-1 van Café Één",
		BodyText: "Tekst",
		BodyHTML: "<p>HTML</p>",
		Attachments: []EmailAttachment{
			{Filename: "Factuur_INV-1.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.4 test")},
		},
	})

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("not a valid message: %v\n%s", err, raw)
	}
	if got := msg.Header.Get("Bcc"); got != "" {
		t.Errorf("header injection got through: Bcc %q", got)
	}
	if got := msg.Header.Get("Reply-To"); !strings.HasPrefix(got, "piet@example.nl") {
		t.Errorf("unexpected Reply-To %q", got)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subject != "Herinnering: factuur INV-1 van Café Één" {
		t.Errorf("subject not round-tripped: %q", subject)
	}

	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])
	var parts []string
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, p.Header.Get("Content-Type"))
		if p.FileName() == "Factuur_INV-1.pdf" {
			data, _ := io.ReadAll(p) // multipart decodes base64? no: read raw and check
			if !bytes.Contains(data, []byte("JVBERi0xLjQgdGVzdA==")) {
				t.Errorf("attachment not base64 encoded: %q", data)
			}
		}
	}
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "multipart/alternative") || !strings.HasPrefix(parts[1], "application/pdf") {
		t.Errorf("unexpected parts: %v", parts)
	}
}
