package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mailtruck/internal/model"
	"mailtruck/internal/repository"
	"mailtruck/internal/service"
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

func TestTrackPixelEndpointIncrementsOpenCount(t *testing.T) {
	store := newStubStore()
	tracker := service.NewTrackerService(store, nil, "https://tracker.example.com")

	message, err := tracker.CreateMessage(service.CreateMessageInput{
		SenderName: "Mail Tracker",
		Subject:    "Pixel test",
		BodyHTML:   "Hello from test",
		Recipients: []string{"alice@example.com"},
	})
	if err != nil {
		t.Fatalf("CreateMessage returned error: %v", err)
	}

	recipient := message.Recipients[0]
	app := NewRouter(tracker)

	req := httptest.NewRequest(http.MethodGet, "/t/"+message.ID+"/pixel.gif?rid="+recipient.ID, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	req.Header.Set("CF-Connecting-IP", "203.0.113.10")
	req.Header.Set("CF-IPCountry", "DE")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test returned error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	updated, err := tracker.GetMessage(message.ID)
	if err != nil {
		t.Fatalf("GetMessage returned error: %v", err)
	}
	if updated.Recipients[0].Opens != 1 {
		t.Fatalf("expected open count 1, got %d", updated.Recipients[0].Opens)
	}
	if updated.Recipients[0].LastOpenedAt == nil {
		t.Fatalf("expected last open timestamp to be recorded")
	}
}

func TestTrackPixelEndpointIncrementsOnRepeatedHits(t *testing.T) {
	store := newStubStore()
	tracker := service.NewTrackerService(store, nil, "https://tracker.example.com")

	message, err := tracker.CreateMessage(service.CreateMessageInput{
		SenderName: "Mail Tracker",
		Subject:    "Repeat open test",
		BodyHTML:   "Hello from test",
		Recipients: []string{"alice@example.com"},
	})
	if err != nil {
		t.Fatalf("CreateMessage returned error: %v", err)
	}

	recipient := message.Recipients[0]
	app := NewRouter(tracker)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/t/"+message.ID+"/pixel.gif?rid="+recipient.ID, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test returned error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", resp.StatusCode)
		}
	}

	updated, err := tracker.GetMessage(message.ID)
	if err != nil {
		t.Fatalf("GetMessage returned error: %v", err)
	}
	if updated.Recipients[0].Opens != 2 {
		t.Fatalf("expected open count 2 after repeated pixel requests, got %d", updated.Recipients[0].Opens)
	}
}

func TestTrackPixelEndpointOnlyUpdatesMatchingRecipient(t *testing.T) {
	store := newStubStore()
	tracker := service.NewTrackerService(store, nil, "https://tracker.example.com")

	message, err := tracker.CreateMessage(service.CreateMessageInput{
		SenderName: "Mail Tracker",
		Subject:    "Group tracking test",
		BodyHTML:   "Hello from test",
		Recipients: []string{"alice@example.com", "bob@example.com"},
	})
	if err != nil {
		t.Fatalf("CreateMessage returned error: %v", err)
	}

	first := message.Recipients[0]
	second := message.Recipients[1]
	app := NewRouter(tracker)

	req := httptest.NewRequest(http.MethodGet, "/t/"+message.ID+"/r/"+first.ID+"/pixel.gif", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test returned error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	updated, err := tracker.GetMessage(message.ID)
	if err != nil {
		t.Fatalf("GetMessage returned error: %v", err)
	}

	if updated.Recipients[0].ID != first.ID || updated.Recipients[1].ID != second.ID {
		t.Fatalf("recipient ordering changed unexpectedly")
	}
	if updated.Recipients[0].Opens != 1 {
		t.Fatalf("expected first recipient open count 1, got %d", updated.Recipients[0].Opens)
	}
	if updated.Recipients[1].Opens != 0 {
		t.Fatalf("expected second recipient open count 0, got %d", updated.Recipients[1].Opens)
	}
}
