package domain

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
)

type ResourceKind string

const (
	ResourceAgent ResourceKind = "agent"
	ResourceSkill ResourceKind = "skill"
)

type SubjectKind string

const (
	SubjectUser SubjectKind = "user"
	SubjectRole SubjectKind = "role"
)

var resourceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)

type Resource struct {
	TenantID    string            `json:"tenant_id"`
	Kind        ResourceKind      `json:"kind"`
	ID          string            `json:"id"`
	DisplayName string            `json:"display_name"`
	Description string            `json:"description,omitempty"`
	Enabled     bool              `json:"enabled"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type Grant struct {
	SubjectKind SubjectKind `json:"subject_kind"`
	SubjectID   string      `json:"subject_id"`
	Action      string      `json:"action"`
}

type Decision struct {
	Allowed        bool   `json:"allowed"`
	PolicyRevision int64  `json:"policy_revision"`
	Reason         string `json:"reason,omitempty"`
}

type CatalogRepository interface {
	SaveResource(ctx context.Context, resource Resource) error
	ListResources(ctx context.Context, tenantID string) ([]Resource, error)
	DeleteResource(ctx context.Context, tenantID string, kind ResourceKind, resourceID string) error
	ReplaceGrants(ctx context.Context, tenantID string, kind ResourceKind, resourceID string, grants []Grant) error
	ListGrants(ctx context.Context, tenantID string, kind ResourceKind, resourceID string) ([]Grant, error)
	Authorized(ctx context.Context, tenantID string, kind ResourceKind, resourceID, action, userID string, roleCodes []string) (bool, error)
	ListAuthorized(ctx context.Context, tenantID, userID string, roleCodes []string) ([]Resource, error)
}

func ValidateResourceRef(kind ResourceKind, resourceID string) error {
	if (kind != ResourceAgent && kind != ResourceSkill) || !resourceIDPattern.MatchString(resourceID) {
		return apperr.Validation("invalid DSH resource kind or ID")
	}
	return nil
}

func ValidateResource(resource Resource) error {
	if err := ValidateResourceRef(resource.Kind, resource.ID); err != nil {
		return err
	}
	if strings.TrimSpace(resource.DisplayName) == "" || len(resource.DisplayName) > 256 || len(resource.Description) > 4096 {
		return apperr.Validation("invalid DSH resource display text")
	}
	return nil
}

func ValidateGrant(grant Grant) error {
	if (grant.SubjectKind != SubjectUser && grant.SubjectKind != SubjectRole) || !resourceIDPattern.MatchString(grant.SubjectID) || grant.Action != "use" {
		return apperr.Validation("invalid DSH resource grant")
	}
	return nil
}
