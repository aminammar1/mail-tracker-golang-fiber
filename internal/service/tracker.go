package service

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ua-parser/uap-go/uaparser"

	"mailtruck/internal/model"
	"mailtruck/internal/repository"
)

type MessageStore interface {
	SaveMessage(message model.Message) error
	UpdateMessage(message model.Message) error
	GetMessage(id string) (model.Message, error)
	ListMessages() []model.Message
}

type MailSender interface {
	IsConfigured() bool
	SendHTML(to string, visibleTo []string, subject, bodyHTML string) error
}

type TrackerService struct {
	store   MessageStore
	sender  MailSender
	baseURL string
}

type CreateMessageInput struct {
	SenderName string   `json:"sender_name"`
	Subject    string   `json:"subject"`
	BodyHTML   string   `json:"body_html"`
	Recipients []string `json:"recipients"`
	SendNow    bool     `json:"send_now"`
}

type TrackOpenInput struct {
	MessageID   string
	RecipientID string
	IPAddress   string
	UserAgent   string
	Country     string
}

type TrackActivityInput struct {
	MessageID   string
	RecipientID string
	Type        string
	IPAddress   string
	UserAgent   string
	Country     string
}

var uaParser = uaparser.NewFromSaved()

const SafeTrackingHTMLLimit = 95 * 1024

func NewTrackerService(store MessageStore, sender MailSender, baseURL string) *TrackerService {
	return &TrackerService{
		store:   store,
		sender:  sender,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

func (s *TrackerService) CreateMessage(input CreateMessageInput) (model.Message, error) {
	recipients, err := normalizeRecipients(input.Recipients)
	if err != nil {
		return model.Message{}, err
	}
	if strings.TrimSpace(input.Subject) == "" {
		return model.Message{}, errors.New("subject is required")
	}
	if strings.TrimSpace(input.BodyHTML) == "" {
		return model.Message{}, errors.New("body_html is required")
	}

	message := model.Message{
		ID:         uuid.NewString(),
		SenderName: strings.TrimSpace(input.SenderName),
		Subject:    strings.TrimSpace(input.Subject),
		BodyHTML:   ensureHTMLDocument(input.BodyHTML),
		VisibleTo:  append([]string(nil), recipients...),
		Status:     model.StatusDraft,
		CreatedAt:  time.Now().UTC(),
		Recipients: make([]model.Recipient, 0, len(recipients)),
	}

	for _, email := range recipients {
		recipientID := uuid.NewString()
		trackingURL := fmt.Sprintf("%s/t/%s/r/%s/pixel.gif", s.baseURL, url.PathEscape(message.ID), url.PathEscape(recipientID))
		personalHTML := BuildTrackedHTML(message.BodyHTML, trackingURL)
		if len([]byte(personalHTML)) > SafeTrackingHTMLLimit {
			return model.Message{}, fmt.Errorf("tracked email body exceeds safe size for reliable tracking; shorten the message or split it")
		}

		message.Recipients = append(message.Recipients, model.Recipient{
			ID:             recipientID,
			Email:          email,
			TrackingURL:    trackingURL,
			PersonalHTML:   personalHTML,
			OpenEvents:     []model.OpenEvent{},
			ActivityEvents: []model.ActivityEvent{},
		})
	}

	if input.SendNow {
		if s.sender == nil || !s.sender.IsConfigured() {
			return model.Message{}, ErrGmailNotConfigured
		}

		for _, recipient := range message.Recipients {
			if err := s.sender.SendHTML(recipient.Email, message.VisibleTo, message.Subject, recipient.PersonalHTML); err != nil {
				return model.Message{}, fmt.Errorf("send to %s: %w", recipient.Email, err)
			}
		}

		now := time.Now().UTC()
		message.Status = model.StatusSent
		message.SentAt = &now
	}

	if err := s.store.SaveMessage(message); err != nil {
		return model.Message{}, err
	}

	return message, nil
}

func (s *TrackerService) TrackOpen(input TrackOpenInput) (model.Message, model.Recipient, error) {
	return s.TrackActivity(TrackActivityInput{
		MessageID:   input.MessageID,
		RecipientID: input.RecipientID,
		Type:        "open",
		IPAddress:   input.IPAddress,
		UserAgent:   input.UserAgent,
		Country:     input.Country,
	})
}

func (s *TrackerService) TrackActivity(input TrackActivityInput) (model.Message, model.Recipient, error) {
	message, err := s.store.GetMessage(input.MessageID)
	if err != nil {
		return model.Message{}, model.Recipient{}, err
	}

	for index := range message.Recipients {
		if message.Recipients[index].ID != input.RecipientID {
			continue
		}

		now := time.Now().UTC()
		device := inferDeviceType(input.UserAgent)
		client := inferClientLabel(input.UserAgent)
		recipient := &message.Recipients[index]

		switch input.Type {
		case "open":
			recipient.Opens++
			recipient.LastOpenedAt = &now
			if recipient.FirstOpenedAt == nil {
				recipient.FirstOpenedAt = &now
			}
			recipient.OpenEvents = append(recipient.OpenEvents, model.OpenEvent{
				ID:        uuid.NewString(),
				OpenedAt:  now,
				IPAddress: strings.TrimSpace(input.IPAddress),
				UserAgent: strings.TrimSpace(input.UserAgent),
				Device:    device,
				Client:    client,
				Country:   strings.TrimSpace(input.Country),
			})
		case "view":
			recipient.Views++
			recipient.LastViewedAt = &now
			if recipient.FirstViewedAt == nil {
				recipient.FirstViewedAt = &now
			}
		case "ack":
			recipient.AcknowledgedAt = &now
		default:
			return model.Message{}, model.Recipient{}, fmt.Errorf("unsupported activity type %q", input.Type)
		}

		recipient.ActivityEvents = append(recipient.ActivityEvents, model.ActivityEvent{
			ID:         uuid.NewString(),
			Type:       input.Type,
			OccurredAt: now,
			IPAddress:  strings.TrimSpace(input.IPAddress),
			UserAgent:  strings.TrimSpace(input.UserAgent),
			Device:     device,
			Client:     client,
			Country:    strings.TrimSpace(input.Country),
		})

		if err := s.store.UpdateMessage(message); err != nil {
			return model.Message{}, model.Recipient{}, err
		}

		return message, message.Recipients[index], nil
	}

	return model.Message{}, model.Recipient{}, repository.ErrMessageNotFound
}

func (s *TrackerService) GetMessage(messageID string) (model.Message, error) {
	return s.store.GetMessage(messageID)
}

func (s *TrackerService) ListMessages() []model.Message {
	return s.store.ListMessages()
}

func (s *TrackerService) SendDraft(messageID string) (model.Message, error) {
	if s.sender == nil || !s.sender.IsConfigured() {
		return model.Message{}, ErrGmailNotConfigured
	}

	message, err := s.store.GetMessage(messageID)
	if err != nil {
		return model.Message{}, err
	}

	for _, recipient := range message.Recipients {
		if err := s.sender.SendHTML(recipient.Email, message.VisibleTo, message.Subject, recipient.PersonalHTML); err != nil {
			return model.Message{}, fmt.Errorf("send to %s: %w", recipient.Email, err)
		}
	}

	now := time.Now().UTC()
	message.Status = model.StatusSent
	message.SentAt = &now

	if err := s.store.UpdateMessage(message); err != nil {
		return model.Message{}, err
	}

	return message, nil
}

func normalizeRecipients(raw []string) ([]string, error) {
	seen := map[string]struct{}{}
	recipients := make([]string, 0, len(raw))

	for _, recipient := range raw {
		candidate := strings.ToLower(strings.TrimSpace(recipient))
		if candidate == "" {
			continue
		}
		if !strings.Contains(candidate, "@") {
			return nil, fmt.Errorf("invalid recipient %q", recipient)
		}
		if _, exists := seen[candidate]; exists {
			continue
		}
		seen[candidate] = struct{}{}
		recipients = append(recipients, candidate)
	}

	if len(recipients) == 0 {
		return nil, errors.New("at least one recipient is required")
	}

	return recipients, nil
}

func ensureHTMLDocument(body string) string {
	trimmed := normalizeLineEndings(strings.TrimSpace(body))
	if strings.Contains(strings.ToLower(trimmed), "<html") {
		return compactHTML(trimmed)
	}
	if looksLikeHTML(trimmed) {
		return compactHTML(fmt.Sprintf("<html><body>%s</body></html>", trimmed))
	}

	return compactHTML(renderPlainTextHTML(trimmed))
}

func appendTrackingPixel(bodyHTML, trackingURL string) string {
	pixel := fmt.Sprintf(`<img src="%s" alt="" width="1" height="1" style="display:block!important;width:1px!important;height:1px!important;border:0!important;min-width:1px!important;min-height:1px!important;overflow:hidden!important;" />`, trackingURL)
	lower := strings.ToLower(bodyHTML)

	if bodyIndex := strings.Index(lower, "<body"); bodyIndex >= 0 {
		if closeIndex := strings.Index(lower[bodyIndex:], ">"); closeIndex >= 0 {
			insertAt := bodyIndex + closeIndex + 1
			if earlyInsertAt := findEarlyPixelInsertAt(lower, insertAt); earlyInsertAt > insertAt {
				insertAt = earlyInsertAt
			}
			return bodyHTML[:insertAt] + pixel + bodyHTML[insertAt:]
		}
	}

	return pixel + bodyHTML
}

func BuildTrackedHTML(bodyHTML, trackingURL string) string {
	return appendTrackingPixel(ensureHTMLDocument(bodyHTML), trackingURL)
}

func EstimateTrackedHTMLSize(bodyHTML string) int {
	return len([]byte(BuildTrackedHTML(
		bodyHTML,
		"https://example.com/t/message/pixel.gif?rid=preview",
	)))
}

func looksLikeHTML(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "<p") ||
		strings.Contains(lower, "<div") ||
		strings.Contains(lower, "<br") ||
		strings.Contains(lower, "<span") ||
		strings.Contains(lower, "<table") ||
		strings.Contains(lower, "<a ") ||
		strings.Contains(lower, "<img") ||
		strings.Contains(lower, "<h1") ||
		strings.Contains(lower, "<h2") ||
		strings.Contains(lower, "<h3") ||
		strings.Contains(lower, "<ul") ||
		strings.Contains(lower, "<ol") ||
		strings.Contains(lower, "<li")
}

func renderPlainTextHTML(value string) string {
	normalized := normalizeLineEndings(value)
	normalized = strings.TrimSpace(regexp.MustCompile(`\n[ \t]*\n[ \t]*\n+`).ReplaceAllString(normalized, "\n\n"))
	blocks := splitPlainTextBlocks(normalized)

	var builder strings.Builder
	builder.WriteString(`<html><body><div style="font-family:Arial,sans-serif;line-height:1.6;color:#111827;">`)
	for _, block := range blocks {
		if strings.TrimSpace(block) == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		for index, line := range lines {
			lines[index] = html.EscapeString(strings.TrimRight(line, " \t"))
		}
		builder.WriteString("<p>")
		builder.WriteString(strings.Join(lines, "<br>"))
		builder.WriteString("</p>")
	}
	builder.WriteString(`</div></body></html>`)
	return builder.String()
}

func splitPlainTextBlocks(value string) []string {
	if value == "" {
		return []string{}
	}

	lines := strings.Split(value, "\n")
	blocks := make([]string, 0, len(lines)/8+1)
	current := make([]string, 0, 30)

	flush := func() {
		if len(current) == 0 {
			return
		}
		blocks = append(blocks, strings.Join(current, "\n"))
		current = current[:0]
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}

		current = append(current, line)
		if len(current) >= 30 {
			flush()
		}
	}

	flush()
	return blocks
}

func compactHTML(value string) string {
	trimmed := strings.TrimSpace(value)
	trimmed = regexp.MustCompile(`>\s+<`).ReplaceAllString(trimmed, "><")
	return trimmed
}

func normalizeLineEndings(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return value
}

func findEarlyPixelInsertAt(lowerHTML string, bodyContentStart int) int {
	const maxPreferredOffset = 2048

	bestIndex := -1
	bestTagLength := 0
	for _, closingTag := range []string{"</p>", "</div>", "</table>", "</h1>", "</h2>", "</h3>", "</li>", "</blockquote>"} {
		index := strings.Index(lowerHTML[bodyContentStart:], closingTag)
		if index == -1 {
			continue
		}
		absoluteIndex := bodyContentStart + index
		if bestIndex == -1 || absoluteIndex < bestIndex {
			bestIndex = absoluteIndex
			bestTagLength = len(closingTag)
		}
	}
	if bestIndex == -1 {
		return bodyContentStart
	}

	insertAt := bestIndex + bestTagLength
	if insertAt-bodyContentStart > maxPreferredOffset {
		return bodyContentStart
	}

	return insertAt
}

func inferDeviceType(userAgent string) string {
	if strings.TrimSpace(userAgent) == "" {
		return "unknown"
	}

	lower := strings.ToLower(userAgent)
	switch {
	case strings.Contains(lower, "googleimageproxy"):
		return "image proxy"
	case strings.Contains(lower, "apple privacy proxy"):
		return "privacy proxy"
	}

	client := uaParser.Parse(userAgent)
	if client.Device.Family != "" && !strings.EqualFold(client.Device.Family, "Other") {
		return client.Device.Family
	}
	if client.Os.Family != "" && !strings.EqualFold(client.Os.Family, "Other") {
		return client.Os.Family
	}

	switch {
	case strings.Contains(lower, "iphone"):
		return "iphone"
	case strings.Contains(lower, "ipad"):
		return "ipad"
	case strings.Contains(lower, "android"):
		return "android"
	case strings.Contains(lower, "windows"):
		return "windows desktop"
	case strings.Contains(lower, "macintosh"), strings.Contains(lower, "mac os"):
		return "mac desktop"
	case strings.Contains(lower, "linux"):
		return "linux desktop"
	default:
		return "unknown"
	}
}

func inferClientLabel(userAgent string) string {
	if strings.TrimSpace(userAgent) == "" {
		return "unknown"
	}

	lower := strings.ToLower(userAgent)
	switch {
	case strings.Contains(lower, "googleimageproxy"):
		return "Google image proxy"
	case strings.Contains(lower, "mail privacy protection"):
		return "Apple Mail Privacy Protection"
	}

	client := uaParser.Parse(userAgent)
	if client.UserAgent.Family != "" && !strings.EqualFold(client.UserAgent.Family, "Other") {
		return client.UserAgent.Family
	}

	switch {
	case strings.Contains(lower, "outlook"):
		return "Outlook"
	case strings.Contains(lower, "thunderbird"):
		return "Thunderbird"
	case strings.Contains(lower, "applewebkit"), strings.Contains(lower, "safari"):
		return "WebKit client"
	case strings.Contains(lower, "gmail"):
		return "Gmail"
	default:
		return "unknown"
	}
}
