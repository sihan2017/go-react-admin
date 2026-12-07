package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type syncConfigPO struct {
	ID              string     `gorm:"column:id;primaryKey"`
	TenantID        string     `gorm:"column:tenant_id"`
	Name            string     `gorm:"column:name"`
	SourceType      string     `gorm:"column:source_type"`
	Enabled         bool       `gorm:"column:enabled"`
	CronExpr        string     `gorm:"column:cron_expr"`
	DefaultRole     string     `gorm:"column:default_role"`
	SafetyThreshold float64    `gorm:"column:safety_threshold"`
	HTTPConfig      []byte     `gorm:"column:http_config;type:jsonb"`
	FieldMapping    []byte     `gorm:"column:field_mapping;type:jsonb"`
	LastCursor      string     `gorm:"column:last_cursor"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (syncConfigPO) TableName() string { return "orgsync_configs" }

type syncRunPO struct {
	ID          string     `gorm:"column:id;primaryKey"`
	TenantID    string     `gorm:"column:tenant_id"`
	ConfigID    string     `gorm:"column:config_id"`
	TriggerType string     `gorm:"column:trigger_type"`
	DryRun      bool       `gorm:"column:dry_run"`
	Status      string     `gorm:"column:status"`
	Summary     []byte     `gorm:"column:summary;type:jsonb"`
	DiffReport  []byte     `gorm:"column:diff_report;type:jsonb"`
	Snapshot    []byte     `gorm:"column:snapshot;type:jsonb"`
	ErrorMsg    string     `gorm:"column:error_msg"`
	StartedAt   time.Time  `gorm:"column:started_at"`
	FinishedAt  *time.Time `gorm:"column:finished_at"`
}

func (syncRunPO) TableName() string { return "orgsync_runs" }

type GormOrgSyncRepo struct{ db *gorm.DB }

func NewGormOrgSyncRepo(db *gorm.DB) *GormOrgSyncRepo { return &GormOrgSyncRepo{db: db} }

func toConfigDomain(po syncConfigPO) domain.SyncConfig {
	var hc domain.HTTPConfig
	var fm domain.FieldMapping
	_ = json.Unmarshal(po.HTTPConfig, &hc)
	_ = json.Unmarshal(po.FieldMapping, &fm)
	return domain.SyncConfig{
		ID: po.ID, TenantID: po.TenantID, Name: po.Name, SourceType: po.SourceType,
		Enabled: po.Enabled, CronExpr: po.CronExpr, DefaultRole: po.DefaultRole,
		SafetyThreshold: po.SafetyThreshold, HTTPConfig: hc, FieldMapping: fm,
		LastCursor: po.LastCursor, LastSyncedAt: po.LastSyncedAt,
		CreatedAt: po.CreatedAt, UpdatedAt: po.UpdatedAt,
	}
}

func (r *GormOrgSyncRepo) ListConfigs(ctx context.Context, tenantID string) ([]domain.SyncConfig, error) {
	var rows []syncConfigPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.SyncConfig, 0, len(rows))
	for _, row := range rows {
		out = append(out, toConfigDomain(row))
	}
	return out, nil
}

func (r *GormOrgSyncRepo) FindConfigByID(ctx context.Context, tenantID, id string) (*domain.SyncConfig, error) {
	var po syncConfigPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := toConfigDomain(po)
	return &c, nil
}

func (r *GormOrgSyncRepo) SaveConfig(ctx context.Context, cfg *domain.SyncConfig) error {
	hcBytes, _ := json.Marshal(cfg.HTTPConfig)
	fmBytes, _ := json.Marshal(cfg.FieldMapping)
	return uow.DBFromContext(ctx, r.db).Save(&syncConfigPO{
		ID: cfg.ID, TenantID: cfg.TenantID, Name: cfg.Name, SourceType: cfg.SourceType,
		Enabled: cfg.Enabled, CronExpr: cfg.CronExpr, DefaultRole: cfg.DefaultRole,
		SafetyThreshold: cfg.SafetyThreshold, HTTPConfig: hcBytes, FieldMapping: fmBytes,
		LastCursor: cfg.LastCursor, LastSyncedAt: cfg.LastSyncedAt,
		CreatedAt: cfg.CreatedAt, UpdatedAt: cfg.UpdatedAt,
	}).Error
}

func (r *GormOrgSyncRepo) DeleteConfig(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&syncConfigPO{}).Error
}

func toRunPO(run *domain.SyncRun) syncRunPO {
	sumBytes, _ := json.Marshal(run.Summary)
	diffBytes, _ := json.Marshal(run.DiffReport)
	var snapBytes []byte
	if run.Snapshot != nil {
		snapBytes, _ = json.Marshal(run.Snapshot)
	}
	return syncRunPO{
		ID: run.ID, TenantID: run.TenantID, ConfigID: run.ConfigID,
		TriggerType: run.TriggerType, DryRun: run.DryRun, Status: run.Status,
		Summary: sumBytes, DiffReport: diffBytes, Snapshot: snapBytes,
		ErrorMsg: run.ErrorMsg, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
	}
}

func toRunDomain(po syncRunPO) domain.SyncRun {
	sum := make(map[string]any)
	_ = json.Unmarshal(po.Summary, &sum)
	var diff domain.DiffReport
	_ = json.Unmarshal(po.DiffReport, &diff)
	var snap *domain.SyncSnapshot
	if len(po.Snapshot) > 0 && string(po.Snapshot) != "null" {
		var s domain.SyncSnapshot
		if err := json.Unmarshal(po.Snapshot, &s); err == nil {
			snap = &s
		}
	}
	return domain.SyncRun{
		ID: po.ID, TenantID: po.TenantID, ConfigID: po.ConfigID,
		TriggerType: po.TriggerType, DryRun: po.DryRun, Status: po.Status,
		Summary: sum, DiffReport: diff, Snapshot: snap,
		ErrorMsg: po.ErrorMsg, StartedAt: po.StartedAt, FinishedAt: po.FinishedAt,
	}
}

func (r *GormOrgSyncRepo) CreateRun(ctx context.Context, run *domain.SyncRun) error {
	po := toRunPO(run)
	return uow.DBFromContext(ctx, r.db).Create(&po).Error
}

func (r *GormOrgSyncRepo) UpdateRun(ctx context.Context, run *domain.SyncRun) error {
	po := toRunPO(run)
	return uow.DBFromContext(ctx, r.db).Save(&po).Error
}

func (r *GormOrgSyncRepo) FindRunByID(ctx context.Context, tenantID, id string) (*domain.SyncRun, error) {
	var po syncRunPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := toRunDomain(po)
	return &d, nil
}

func (r *GormOrgSyncRepo) ListRuns(ctx context.Context, tenantID, configID string, limit int) ([]domain.SyncRun, error) {
	if limit <= 0 {
		limit = 20
	}
	q := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID)
	if configID != "" {
		q = q.Where("config_id = ?", configID)
	}
	var rows []syncRunPO
	if err := q.Order("started_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.SyncRun, 0, len(rows))
	for _, row := range rows {
		out = append(out, toRunDomain(row))
	}
	return out, nil
}
