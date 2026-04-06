package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strings"
	"time"

	"mailtruck/internal/config"
)

var ErrGmailNotConfigured = errors.New("gmail smtp credentials are not configured")

type GmailSender struct {
	user        string
	appPassword string
	fromName    string
	smtpHost    string
	smtpAddress string
}

func NewGmailSender(cfg config.Config) *GmailSender {
	return &GmailSender{
		user:        cfg.GmailSMTPUser,
		appPassword: cfg.GmailAppPassword,
		fromName:    cfg.GmailFromName,
		smtpHost:    "smtp.gmail.com",
		smtpAddress: "smtp.gmail.com:587",
	}
}

func (s *GmailSender) IsConfigured() bool {
	return s.user != "" && s.appPassword != ""
}

func (s *GmailSender) SendHTML(to string, visibleTo []string, subject, bodyHTML string) error {
	if !s.IsConfigured() {
		return ErrGmailNotConfigured
	}

	from := mail.Address{Name: s.fromName, Address: s.user}
	auth := smtp.PlainAuth("", s.user, s.appPassword, s.smtpHost)
	message, err := composeMultipartMessage(from, visibleTo, subject, bodyHTML)
	if err != nil {
		return err
	}

	return smtp.SendMail(s.smtpAddress, auth, s.user, []string{to}, message)
}

func writeHeader(buffer *bytes.Buffer, key, value string) {
	buffer.WriteString(fmt.Sprintf("%s: %s\r\n", key, strings.TrimSpace(value)))
}

func composeMultipartMessage(from mail.Address, visibleTo []string, subject, bodyHTML string) ([]byte, error) {
	var message bytes.Buffer
	writer := multipart.NewWriter(&message)

	writeHeader(&message, "From", from.String())
	writeHeader(&message, "To", formatVisibleToHeader(visibleTo))
	writeHeader(&message, "Subject", mime.QEncoding.Encode("utf-8", subject))
	writeHeader(&message, "Date", time.Now().UTC().Format(time.RFC1123Z))
	writeHeader(&message, "MIME-Version", "1.0")
	writeHeader(&message, "Content-Type", fmt.Sprintf(`multipart/alternative; boundary="%s"`, writer.Boundary()))
	writeHeader(&message, "X-MailTracker-Body-SHA256", bodyDigest(bodyHTML))
	message.WriteString("\r\n")

	plainText := buildPlainTextFallback(bodyHTML)
	if err := writeMultipartQuotedPrintablePart(writer, `text/plain; charset="UTF-8"`, plainText); err != nil {
		return nil, err
	}
	if err := writeMultipartQuotedPrintablePart(writer, `text/html; charset="UTF-8"`, bodyHTML); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	return message.Bytes(), nil
}

func writeMultipartQuotedPrintablePart(writer *multipart.Writer, contentType, body string) error {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", contentType)
	header.Set("Content-Transfer-Encoding", "quoted-printable")

	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}

	qp := quotedprintable.NewWriter(part)
	if _, err := qp.Write([]byte(body)); err != nil {
		return err
	}
	return qp.Close()
}

func buildPlainTextFallback(bodyHTML string) string {
	text := strings.NewReplacer(
		"<br>", "\n",
		"<br/>", "\n",
		"<br />", "\n",
		"</p>", "\n\n",
		"</div>", "\n",
		"</li>", "\n",
		"</tr>", "\n",
		"</table>", "\n",
		"</h1>", "\n\n",
		"</h2>", "\n\n",
		"</h3>", "\n\n",
	).Replace(bodyHTML)
	text = regexp.MustCompile(`(?is)<[^>]+>`).ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = normalizeLineEndings(text)
	text = regexp.MustCompile(`\n{3,}`).ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

func formatVisibleToHeader(recipients []string) string {
	formatted := make([]string, 0, len(recipients))
	for _, recipient := range recipients {
		trimmed := strings.TrimSpace(recipient)
		if trimmed == "" {
			continue
		}
		address := &mail.Address{Address: trimmed}
		formatted = append(formatted, address.String())
	}
	return strings.Join(formatted, ", ")
}

func bodyDigest(body string) string {
	sum := sha256.Sum256([]byte(body))
	return fmt.Sprintf("%x", sum[:])
}
