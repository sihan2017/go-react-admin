package domain

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
)

// Phase 2 Metadata-Driven Dynamic Model Engine Contracts (SAP Clean Core / Kingdee BOS style)

type StorageStrategy string

const (
	StorageJSONB StorageStrategy = "jsonb" // Default: flexible shared table JSONB + GIN index
	StorageTable StorageStrategy = "table" // Materialized: dedicated PostgreSQL DDL table
)

type FieldType string

const (
	FieldString   FieldType = "string"
	FieldText     FieldType = "text"
	FieldNumber   FieldType = "number"
	FieldBoolean  FieldType = "boolean"
	FieldDateTime FieldType = "datetime"
	FieldEnum     FieldType = "enum"
	FieldRef      FieldType = "ref" // Foreign reference to org.user, org.organization, or dyn.<model>
)

type FieldDef struct {
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	LabelEn     string    `json:"label_en,omitempty"`
	Type        FieldType `json:"type"`
	Required    bool      `json:"required"`
	Indexed     bool      `json:"indexed"`
	Unique      bool      `json:"unique"`
	Searchable  bool      `json:"searchable"`
	ShowInList  bool      `json:"show_in_list"`
	Placeholder string    `json:"placeholder,omitempty"`
	DefaultExpr string    `json:"default_expr,omitempty"` // Sandboxed pure expression, e.g. seq("CUST"), now(), "normal"
	Min         *float64  `json:"min,omitempty"`
	Max         *float64  `json:"max,omitempty"`
	Pattern     string    `json:"pattern,omitempty"`
	EnumValues  []string  `json:"enum_values,omitempty"`
	RefTarget   string    `json:"ref_target,omitempty"` // e.g. org.user, org.organization, dyn.customer
}

type ValidationRule struct {
	Name       string `json:"name"`
	Expression string `json:"expression"` // Sandboxed boolean expression evaluated before save
	Message    string `json:"message"`
}

type ModelDef struct {
	ID              string           `json:"id"`
	TenantID        string           `json:"tenant_id"`
	Name            string           `json:"name"` // e.g. "customer", "project_delivery" -> resourceType "dyn.customer"
	DisplayName     string           `json:"display_name"`
	DisplayNameEn   string           `json:"display_name_en,omitempty"`
	Description     string           `json:"description,omitempty"`
	Icon            string           `json:"icon,omitempty"`
	StorageStrategy StorageStrategy  `json:"storage_strategy"`
	TableName       string           `json:"table_name,omitempty"`
	Version         int              `json:"version"`
	Fields          []FieldDef       `json:"fields"`
	Validations     []ValidationRule `json:"validations,omitempty"`
	Status          string           `json:"status"` // draft | published
	ExposeMenu      bool             `json:"expose_menu"`
	RecordCount     int64            `json:"record_count,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

var identRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

var reservedIdents = map[string]bool{
	"id": true, "tenant_id": true, "model_name": true, "org_id": true, "owner_id": true,
	"version": true, "created_at": true, "updated_at": true, "data": true, "select": true,
	"from": true, "where": true, "table": true, "user": true, "group": true, "order": true,
}

// ValidateIdent validates SQL-safe lowercase snake_case model and field identifiers.
func ValidateIdent(s string) error {
	if !identRegex.MatchString(s) {
		return apperr.Validation(fmt.Sprintf("identifier %q must match ^[a-z][a-z0-9_]{1,40}$", s))
	}
	if reservedIdents[s] {
		return apperr.Validation(fmt.Sprintf("identifier %q is reserved", s))
	}
	return nil
}

func (m *ModelDef) Validate() error {
	m.Name = strings.TrimSpace(m.Name)
	if err := ValidateIdent(m.Name); err != nil {
		return fmt.Errorf("invalid model name: %w", err)
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		return apperr.Validation("display_name is required")
	}
	if m.StorageStrategy == "" {
		m.StorageStrategy = StorageJSONB
	}
	if m.StorageStrategy != StorageJSONB && m.StorageStrategy != StorageTable {
		return apperr.Validation("storage_strategy must be jsonb or table")
	}
	if m.StorageStrategy == StorageTable && m.TableName == "" {
		m.TableName = "dyn_t_" + m.Name
	}
	if len(m.Fields) == 0 {
		return apperr.Validation("at least one field definition is required")
	}
	seen := make(map[string]bool, len(m.Fields))
	for i := range m.Fields {
		f := &m.Fields[i]
		f.Name = strings.TrimSpace(f.Name)
		if err := ValidateIdent(f.Name); err != nil {
			return fmt.Errorf("field %d: %w", i, err)
		}
		if seen[f.Name] {
			return apperr.Validation(fmt.Sprintf("duplicate field name %q", f.Name))
		}
		seen[f.Name] = true
		if strings.TrimSpace(f.Label) == "" {
			f.Label = f.Name
		}
		switch f.Type {
		case FieldString, FieldText, FieldNumber, FieldBoolean, FieldDateTime, FieldEnum, FieldRef:
		default:
			return apperr.Validation(fmt.Sprintf("field %q has unsupported type %q", f.Name, f.Type))
		}
		if f.Type == FieldEnum && len(f.EnumValues) == 0 {
			return apperr.Validation(fmt.Sprintf("enum field %q requires non-empty enum_values", f.Name))
		}
		if f.DefaultExpr != "" {
			if err := ValidateExprSyntax(f.DefaultExpr); err != nil {
				return apperr.Validation(fmt.Sprintf("field %q default_expr invalid: %v", f.Name, err))
			}
		}
	}
	for _, v := range m.Validations {
		if strings.TrimSpace(v.Expression) == "" {
			return apperr.Validation("validation rule expression cannot be empty")
		}
		if err := ValidateExprSyntax(v.Expression); err != nil {
			return apperr.Validation(fmt.Sprintf("validation rule %q invalid syntax: %v", v.Name, err))
		}
	}
	return nil
}

// Record represents a dynamic entity instance stored under JSONB or a materialized table.
type Record struct {
	ID        string         `json:"id"`
	TenantID  string         `json:"tenant_id"`
	ModelName string         `json:"model_name"`
	OrgID     *string        `json:"org_id,omitempty"`
	OrgName   string         `json:"org_name,omitempty"`
	OwnerID   string         `json:"owner_id"`
	OwnerName string         `json:"owner_name,omitempty"`
	Data      map[string]any `json:"data"`
	Version   int            `json:"version"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type RecordQuery struct {
	TenantID string
	Keyword  string
	OrgID    string
	Access   []RecordAccessClause
	Filters  map[string]string
	SortBy   string
	SortDesc bool
	Page     int
	PageSize int
}

// RecordAccessClause limits a record to the intersection of the non-nil dimensions.
type RecordAccessClause struct{ IDs, OrgIDs, OwnerIDs []string }

// ModelHook allows strongly-typed Go extensions on dynamic models without unsafe arbitrary scripting.
type ModelHook interface {
	ModelName() string // Exact model name or "*" for all models
	BeforeSave(ctx context.Context, rec *Record) error
	AfterSave(ctx context.Context, rec *Record) error
}

// SubjectLookup resolves user & organization display names for dynamic records.
type SubjectLookup interface {
	LookupUserNames(ctx context.Context, tenantID string, userIDs []string) (map[string]string, error)
	LookupOrgNames(ctx context.Context, tenantID string, orgIDs []string) (map[string]string, error)
}

// DynamicRepository persists model definitions, physical DDL tables, and dynamic records.
type DynamicRepository interface {
	CreateModelDef(ctx context.Context, def *ModelDef) error
	UpdateModelDef(ctx context.Context, def *ModelDef, expectedVersion int) error
	GetModelDef(ctx context.Context, tenantID, name string) (*ModelDef, error)
	ListModelDefs(ctx context.Context, tenantID string) ([]ModelDef, error)
	DeleteModelDef(ctx context.Context, tenantID, name string) error

	PreviewDDL(def ModelDef) (string, error)
	EnsurePhysicalTable(ctx context.Context, def ModelDef) error
	MaterializeToTable(ctx context.Context, def *ModelDef) (migrated int64, err error)

	CreateRecord(ctx context.Context, def ModelDef, rec *Record) error
	UpdateRecord(ctx context.Context, def ModelDef, rec *Record) error
	GetRecord(ctx context.Context, def ModelDef, tenantID, id string) (*Record, error)
	DeleteRecord(ctx context.Context, def ModelDef, tenantID, id string, expectedVersion int) error
	QueryRecords(ctx context.Context, def ModelDef, q RecordQuery) ([]Record, int64, error)
	CountRecordsByModel(ctx context.Context, tenantID string, models []ModelDef) (map[string]int64, error)
}
