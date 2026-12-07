package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Event represents a domain or integration event.
type Event struct {
	ID         string          `json:"id"`
	Topic      string          `json:"topic"`
	TenantID   string          `json:"tenant_id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

// New creates a structured Event by marshaling payload to JSON.
func New(topic, tenantID string, payload any) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, err
	}
	if tenantID == "" {
		tenantID = "default"
	}
	return Event{
		ID:         uuid.NewString(),
		Topic:      topic,
		TenantID:   tenantID,
		OccurredAt: time.Now().UTC(),
		Payload:    raw,
	}, nil
}

// Handler consumes an event.
type Handler func(ctx context.Context, evt Event) error

// Bus defines an asynchronous or synchronous event bus.
type Bus interface {
	Publish(ctx context.Context, evt Event) error
	Subscribe(topic string, handler Handler)
}
