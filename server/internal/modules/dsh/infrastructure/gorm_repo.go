package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type revocationEventPO struct {
	EventID          string     `gorm:"column:event_id;primaryKey"`
	TenantID         string     `gorm:"column:tenant_id"`
	EventType        string     `gorm:"column:event_type"`
	Payload          []byte     `gorm:"column:payload;type:jsonb"`
	DeliveryState    string     `gorm:"column:delivery_state"`
	DeliveryAttempts int        `gorm:"column:delivery_attempts"`
	LastError        string     `gorm:"column:last_error"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	DeliveredAt      *time.Time `gorm:"column:delivered_at"`
}

func (revocationEventPO) TableName() string { return "dsh_revocation_events" }

type GormRevocationRepo struct{ db *gorm.DB }

func NewGormRevocationRepo(db *gorm.DB) *GormRevocationRepo {
	return &GormRevocationRepo{db: db}
}

func (r *GormRevocationRepo) SaveEvent(ctx context.Context, event domain.RevocationEvent, payload []byte) error {
	row := revocationEventPO{
		EventID: event.EventID, TenantID: event.TenantID, EventType: event.Type,
		Payload: payload, DeliveryState: "pending", CreatedAt: event.OccurredAt,
	}
	return uow.DBFromContext(ctx, r.db).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (r *GormRevocationRepo) PendingEvent(ctx context.Context, eventID string) (*domain.RevocationEvent, error) {
	var row revocationEventPO
	err := uow.DBFromContext(ctx, r.db).Where("event_id = ? AND delivery_state = ?", eventID, "pending").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var event domain.RevocationEvent
	if err := json.Unmarshal(row.Payload, &event); err != nil {
		return nil, err
	}
	return &event, nil
}

func (r *GormRevocationRepo) PendingEvents(ctx context.Context, limit int) ([]domain.RevocationEvent, error) {
	var rows []revocationEventPO
	if err := uow.DBFromContext(ctx, r.db).Where("delivery_state = ?", "pending").Order("created_at").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.RevocationEvent, 0, len(rows))
	for _, row := range rows {
		var event domain.RevocationEvent
		if err := json.Unmarshal(row.Payload, &event); err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, nil
}

func (r *GormRevocationRepo) MarkDelivered(ctx context.Context, eventID string, deliveredAt time.Time) error {
	return uow.DBFromContext(ctx, r.db).Model(&revocationEventPO{}).Where("event_id = ?", eventID).
		Updates(map[string]any{"delivery_state": "delivered", "delivered_at": deliveredAt, "last_error": ""}).Error
}

func (r *GormRevocationRepo) RecordDeliveryFailure(ctx context.Context, eventID, reason string) error {
	if len(reason) > 128 {
		reason = reason[:128]
	}
	return uow.DBFromContext(ctx, r.db).Model(&revocationEventPO{}).Where("event_id = ?", eventID).
		Updates(map[string]any{"delivery_attempts": gorm.Expr("delivery_attempts + 1"), "last_error": reason}).Error
}
