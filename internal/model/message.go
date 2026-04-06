package model

import "time"

type MessageStatus string

const (
	StatusDraft MessageStatus = "draft"
	StatusSent  MessageStatus = "sent"
)

type Message struct {
	ID         string        `json:"id" bson:"_id"`
	SenderName string        `json:"sender_name" bson:"sender_name"`
	Subject    string        `json:"subject" bson:"subject"`
	BodyHTML   string        `json:"body_html" bson:"body_html"`
	VisibleTo  []string      `json:"visible_to" bson:"visible_to"`
	Status     MessageStatus `json:"status" bson:"status"`
	CreatedAt  time.Time     `json:"created_at" bson:"created_at"`
	SentAt     *time.Time    `json:"sent_at,omitempty" bson:"sent_at,omitempty"`
	Recipients []Recipient   `json:"recipients" bson:"recipients"`
}

type Recipient struct {
	ID             string          `json:"id" bson:"id"`
	Email          string          `json:"email" bson:"email"`
	TrackingURL    string          `json:"tracking_url" bson:"tracking_url"`
	ViewURL        string          `json:"view_url" bson:"view_url"`
	AckURL         string          `json:"ack_url" bson:"ack_url"`
	PersonalHTML   string          `json:"personal_html" bson:"personal_html"`
	Opens          int             `json:"opens" bson:"opens"`
	Views          int             `json:"views" bson:"views"`
	FirstOpenedAt  *time.Time      `json:"first_opened_at,omitempty" bson:"first_opened_at,omitempty"`
	LastOpenedAt   *time.Time      `json:"last_opened_at,omitempty" bson:"last_opened_at,omitempty"`
	FirstViewedAt  *time.Time      `json:"first_viewed_at,omitempty" bson:"first_viewed_at,omitempty"`
	LastViewedAt   *time.Time      `json:"last_viewed_at,omitempty" bson:"last_viewed_at,omitempty"`
	AcknowledgedAt *time.Time      `json:"acknowledged_at,omitempty" bson:"acknowledged_at,omitempty"`
	OpenEvents     []OpenEvent     `json:"open_events" bson:"open_events"`
	ActivityEvents []ActivityEvent `json:"activity_events" bson:"activity_events"`
}

type OpenEvent struct {
	ID        string    `json:"id" bson:"id"`
	OpenedAt  time.Time `json:"opened_at" bson:"opened_at"`
	IPAddress string    `json:"ip_address" bson:"ip_address"`
	UserAgent string    `json:"user_agent" bson:"user_agent"`
	Device    string    `json:"device" bson:"device"`
	Client    string    `json:"client" bson:"client"`
	Country   string    `json:"country" bson:"country"`
}

type ActivityEvent struct {
	ID         string    `json:"id" bson:"id"`
	Type       string    `json:"type" bson:"type"`
	OccurredAt time.Time `json:"occurred_at" bson:"occurred_at"`
	IPAddress  string    `json:"ip_address" bson:"ip_address"`
	UserAgent  string    `json:"user_agent" bson:"user_agent"`
	Device     string    `json:"device" bson:"device"`
	Client     string    `json:"client" bson:"client"`
	Country    string    `json:"country" bson:"country"`
}
