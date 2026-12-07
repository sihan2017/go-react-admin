package domain

import (
	"context"
	"time"
)

const (
	EventSessionRevoked       = "session.revoked"
	EventUserRevoked          = "user.revoked"
	EventAuthorizationChanged = "authorization.changed"
)

type RevocationEvent struct {
	EventID        string    `json:"event_id"`
	Type           string    `json:"type"`
	TenantID       string    `json:"tenant_id"`
	UserID         string    `json:"user_id,omitempty"`
	LoginSessionID string    `json:"login_session_id,omitempty"`
	PolicyRevision int64     `json:"policy_revision"`
	OccurredAt     time.Time `json:"occurred_at"`
}

type RevocationRepository interface {
	SaveEvent(ctx context.Context, event RevocationEvent, payload []byte) error
	PendingEvent(ctx context.Context, eventID string) (*RevocationEvent, error)
	PendingEvents(ctx context.Context, limit int) ([]RevocationEvent, error)
	MarkDelivered(ctx context.Context, eventID string, deliveredAt time.Time) error
	RecordDeliveryFailure(ctx context.Context, eventID, reason string) error
}
