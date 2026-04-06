package service

import (
	"strings"
	"testing"

	"mailtruck/internal/model"
	"mailtruck/internal/repository"
)

type stubStore struct {
	messages map[string]model.Message
}

func newStubStore() *stubStore {
	return &stubStore{messages: map[string]model.Message{}}
}

func (s *stubStore) SaveMessage(message model.Message) error {
	s.messages[message.ID] = message
	return nil
}

func (s *stubStore) UpdateMessage(message model.Message) error {
	s.messages[message.ID] = message
	return nil
}

func (s *stubStore) GetMessage(id string) (model.Message, error) {
	message, ok := s.messages[id]
	if !ok {
		return model.Message{}, repository.ErrMessageNotFound
	}
	return message, nil
}

func (s *stubStore) ListMessages() []model.Message {
	messages := make([]model.Message, 0, len(s.messages))
	for _, message := range s.messages {
		messages = append(messages, message)
	}
	return messages
}

func TestEnsureHTMLDocumentConvertsPlainTextSafely(t *testing.T) {
	body := "Hello <team>\nThis is a long plain text email."

	result := ensureHTMLDocument(body)

	if !strings.Contains(result, "<p>") || !strings.Contains(result, "<br>") {
		t.Fatalf("expected paragraph conversion, got %q", result)
	}
	if !strings.Contains(result, "Hello &lt;team&gt;") {
		t.Fatalf("expected escaped HTML, got %q", result)
	}
	if strings.Contains(result, "<team>") {
		t.Fatalf("expected raw tag to be escaped, got %q", result)
	}
}

func TestEnsureHTMLDocumentKeepsHTMLBody(t *testing.T) {
	body := "<p>Hello team</p>"

	result := ensureHTMLDocument(body)

	if !strings.Contains(result, body) {
		t.Fatalf("expected HTML body to stay intact, got %q", result)
	}
}

func TestAppendTrackingPixelPutsPixelNearBodyStart(t *testing.T) {
	body := "<html><body><p>Hello team</p></body></html>"
	result := appendTrackingPixel(body, "https://example.com/pixel.gif")

	bodyIndex := strings.Index(result, "<body>")
	pixelIndex := strings.Index(result, "pixel.gif")
	paragraphIndex := strings.Index(result, "<p>Hello team</p>")

	if bodyIndex == -1 || pixelIndex == -1 || paragraphIndex == -1 {
		t.Fatalf("expected body, pixel and paragraph in result: %q", result)
	}
	if !(bodyIndex < paragraphIndex && paragraphIndex < pixelIndex) {
		t.Fatalf("expected pixel right after the first visible block, got %q", result)
	}
}

func TestInferDeviceTypeRecognizesWindowsAndIPhone(t *testing.T) {
	windowsUA := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
	iphoneUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1"

	if device := strings.ToLower(inferDeviceType(windowsUA)); !strings.Contains(device, "windows") {
		t.Fatalf("expected windows device, got %q", device)
	}
	if device := strings.ToLower(inferDeviceType(iphoneUA)); !(strings.Contains(device, "iphone") || strings.Contains(device, "ios")) {
		t.Fatalf("expected iphone or ios device, got %q", device)
	}
}

func TestBuildTrackedHTMLAddsPixelForPlainTextMessage(t *testing.T) {
	result := BuildTrackedHTML("Hello team from plain text", "https://example.com/t/message/r/recipient/pixel.gif")

	if !strings.Contains(result, "/r/recipient/pixel.gif") {
		t.Fatalf("expected tracking pixel in body, got %q", result)
	}
	if strings.Contains(result, "Confirm receipt") || strings.Contains(result, "browser version") {
		t.Fatalf("expected hidden pixel only, got %q", result)
	}
	if !strings.Contains(result, "<p>Hello team from plain text</p>") {
		t.Fatalf("expected paragraph html conversion, got %q", result)
	}
}

func TestBuildTrackedHTMLAddsPixelForLongFileStyleMessage(t *testing.T) {
	body := strings.Repeat("This is a long file email line for tracking checks.\n", 600)
	result := BuildTrackedHTML(body, "https://example.com/t/message/r/recipient/pixel.gif")

	bodyIndex := strings.Index(strings.ToLower(result), "<body")
	pixelIndex := strings.Index(result, "pixel.gif")
	firstLineIndex := strings.Index(result, "This is a long file email line")
	if bodyIndex == -1 || pixelIndex == -1 || firstLineIndex == -1 {
		t.Fatalf("expected body, pixel and long content in result: %q", result[:minInt(len(result), 400)])
	}
	if !(bodyIndex < firstLineIndex && firstLineIndex < pixelIndex) {
		t.Fatalf("expected pixel to be inserted after the first visible block")
	}
	if pixelIndex > len(result)/2 {
		t.Fatalf("expected pixel to be placed early in long html body")
	}
}

func TestSplitPlainTextBlocksChunksWithoutBlankLines(t *testing.T) {
	body := strings.Repeat("line\n", 95)
	blocks := splitPlainTextBlocks(body)

	if len(blocks) < 3 {
		t.Fatalf("expected chunked blocks for long plain text, got %d", len(blocks))
	}
}

func TestCreateMessageRejectsOversizedTrackedBody(t *testing.T) {
	store := newStubStore()
	tracker := NewTrackerService(store, nil, "https://tracker.example.com")
	body := strings.Repeat("Large tracked message line with enough content to exceed the safe html budget.\n", 2500)

	_, err := tracker.CreateMessage(CreateMessageInput{
		SenderName: "Mail Tracker",
		Subject:    "Large tracked email",
		BodyHTML:   body,
		Recipients: []string{"alice@example.com"},
	})
	if err == nil {
		t.Fatalf("expected oversized tracked body error")
	}
	if !strings.Contains(err.Error(), "safe size") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
