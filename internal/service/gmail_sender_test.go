package service

import (
	"net/mail"
	"strings"
	"testing"

	"mailtruck/internal/config"
)

func TestBodyDigestHasExpectedLength(t *testing.T) {
	digest := bodyDigest("<html><body>Hello</body></html>")
	if len(digest) != 64 {
		t.Fatalf("expected sha256 hex digest length 64, got %d", len(digest))
	}
}

func TestFormatVisibleToHeader(t *testing.T) {
	header := formatVisibleToHeader([]string{"alice@example.com", "bob@example.com"})
	if !strings.Contains(header, "alice@example.com") || !strings.Contains(header, "bob@example.com") {
		t.Fatalf("unexpected To header: %q", header)
	}
}

func TestNewGmailSenderDefaults(t *testing.T) {
	sender := NewGmailSender(config.Config{})
	if sender.smtpAddress != "smtp.gmail.com:587" {
		t.Fatalf("unexpected smtp address: %q", sender.smtpAddress)
	}
}

func TestComposeMultipartMessageIncludesPlainTextAndHTML(t *testing.T) {
	from := mail.Address{Name: "Mail Tracker", Address: "sender@example.com"}
	message, err := composeMultipartMessage(from, []string{"alice@example.com"}, "Hello", "<html><body><p>Hello team</p></body></html>")
	if err != nil {
		t.Fatalf("composeMultipartMessage returned error: %v", err)
	}

	content := string(message)
	if !strings.Contains(content, "multipart/alternative") {
		t.Fatalf("expected multipart content type, got %q", content)
	}
	if !strings.Contains(content, `text/plain; charset="UTF-8"`) {
		t.Fatalf("expected plain text part, got %q", content)
	}
	if !strings.Contains(content, `text/html; charset="UTF-8"`) {
		t.Fatalf("expected html part, got %q", content)
	}
}

func TestBuildPlainTextFallbackStripsHTML(t *testing.T) {
	result := buildPlainTextFallback("<html><body><p>Hello<br>World</p></body></html>")

	if strings.Contains(result, "<p>") || strings.Contains(result, "<body>") {
		t.Fatalf("expected HTML tags to be removed, got %q", result)
	}
	if !strings.Contains(result, "Hello\nWorld") {
		t.Fatalf("expected line break preserved, got %q", result)
	}
}
