package domain

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

type Source string

const (
	SourceLocal Source = "local"
	SourceSync  Source = "sync"
	SourceSSO   Source = "sso"
)

type Gender string

const (
	GenderMale    Gender = "male"
	GenderFemale  Gender = "female"
	GenderUnknown Gender = "unknown"
)

// Organization represents an organizational unit in a materialized path hierarchy (supports 7+ levels).
type Organization struct {
	ID           string         `json:"id"`
	TenantID     string         `json:"tenant_id"`
	ParentID     *string        `json:"parent_id"`
	Code         string         `json:"code"`
	Name         string         `json:"name"`
	OrgType      string         `json:"org_type"` // group | division | company | center | department | section | team
	Description  string         `json:"description"`
	Path         string         `json:"path"` // e.g. "/root-id/child-id/"
	Depth        int            `json:"depth"`
	SortOrder    int            `json:"sort_order"`
	Status       Status         `json:"status"`
	LeaderID     *string        `json:"leader_id"`
	Source       Source         `json:"source"`
	SyncConfigID string         `json:"-"`
	ExternalID   string         `json:"external_id,omitempty"`
	Ext          map[string]any `json:"ext,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// BuildPath computes materialized path & depth from parent.
func BuildPath(id string, parent *Organization) (string, int) {
	if parent == nil {
		return "/" + id + "/", 0
	}
	p := strings.TrimSuffix(parent.Path, "/") + "/" + id + "/"
	return p, parent.Depth + 1
}

// Position represents a job role/title within an organization.
type Position struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      Status    `json:"status"`
	Source      Source    `json:"source"`
	ExternalID  string    `json:"external_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// User is the unified account entity shared by admin and portal applications.
type User struct {
	ID           string
	TenantID     string
	Code         string // Business employee code, e.g. EMP00001
	Username     string
	DisplayName  string
	Gender       Gender
	Email        string
	Phone        string
	Title        string
	AvatarURL    string
	PasswordHash string
	Status       Status
	PrimaryOrgID *string
	Source       Source
	SyncConfigID string `json:"-"`
	ExternalID   string
	Ext          map[string]any // Phase 2 metadata extension fields
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (u *User) IsActive() bool {
	return u.Status == StatusActive
}

func (u *User) EffectiveTenantSafe() string {
	if u.TenantID == "" {
		return "default"
	}
	return u.TenantID
}

func (u *User) SetPassword(plain string) error {
	h, err := HashPassword(plain)
	if err != nil {
		return err
	}
	u.PasswordHash = h
	return nil
}

func (u *User) CheckPassword(plain string) bool {
	return VerifyPassword(plain, u.PasswordHash)
}

type UserBasic struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Username     string  `json:"username"`
	DisplayName  string  `json:"display_name"`
	AvatarURL    string  `json:"avatar_url"`
	PrimaryOrgID *string `json:"primary_org_id,omitempty"`
}

// Membership links a User to an Organization and optional Position.
type Membership struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	UserID     string    `json:"user_id"`
	OrgID      string    `json:"org_id"`
	PositionID *string   `json:"position_id,omitempty"`
	IsPrimary  bool      `json:"is_primary"`
	IsLeader   bool      `json:"is_leader"`
	Source     Source    `json:"source"`
	CreatedAt  time.Time `json:"created_at"`
}

// Argon2id password hashing helpers
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	const (
		memory      = 64 * 1024
		iterations  = 3
		parallelism = 2
		keyLen      = 32
	)
	hash := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, iterations, parallelism, b64Salt, b64Hash), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(actual, expectedHash) == 1
}

type UserFilter struct {
	TenantID        string
	Access          []UserAccessClause // nil for internal reads, an empty slice denies all records
	RequestedOrgIDs []string
	OrgIDs          []string // Empty means no org restriction
	OwnerID         string   // Non-empty restricts to specific user ID (SELF scope)
	Keyword         string
	Status          string
	Source          string
	Gender          string
	RoleCode        string
	Offset          int
	Limit           int
}

type UserAccessClause struct {
	UserIDs []string
	OrgIDs  []string
}

type PersonnelBucket struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type PersonnelStats struct {
	Total          int64             `json:"users_total"`
	Active         int64             `json:"users_active"`
	ByGender       []PersonnelBucket `json:"users_by_gender"`
	BySource       []PersonnelBucket `json:"users_by_source"`
	ByStatus       []PersonnelBucket `json:"users_by_status"`
	ByOrganization []PersonnelBucket `json:"users_by_organization"`
}

type OrgRepository interface {
	Create(ctx context.Context, org *Organization) error
	Update(ctx context.Context, org *Organization) error
	UpdatePathPrefix(ctx context.Context, tenantID, oldPrefix, newPrefix string, depthDelta int) error
	FindByID(ctx context.Context, tenantID, id string) (*Organization, error)
	FindByCode(ctx context.Context, tenantID, code string) (*Organization, error)
	FindByExternalID(ctx context.Context, tenantID, extID string) (*Organization, error)
	ListAll(ctx context.Context, tenantID string) ([]Organization, error)
	ListSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error)
	ListActiveSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error)
	Delete(ctx context.Context, tenantID, id string) error
}

type PositionRepository interface {
	Create(ctx context.Context, pos *Position) error
	Update(ctx context.Context, pos *Position) error
	FindByID(ctx context.Context, tenantID, id string) (*Position, error)
	FindByCode(ctx context.Context, tenantID, code string) (*Position, error)
	FindByExternalID(ctx context.Context, tenantID, extID string) (*Position, error)
	ListAll(ctx context.Context, tenantID string) ([]Position, error)
	Delete(ctx context.Context, tenantID, id string) error
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	Update(ctx context.Context, user *User) error
	UpdateStatusBatch(ctx context.Context, tenantID string, ids []string, status Status) (int64, error)
	FindByID(ctx context.Context, tenantID, id string) (*User, error)
	FindForUpdate(ctx context.Context, tenantID, id string) (*User, error)
	PersonnelStats(ctx context.Context, filter UserFilter) (PersonnelStats, error)
	FindByCode(ctx context.Context, tenantID, code string) (*User, error)
	FindByUsername(ctx context.Context, tenantID, username string) (*User, error)
	FindByEmail(ctx context.Context, tenantID, email string) (*User, error)
	FindByExternalID(ctx context.Context, tenantID, extID string) (*User, error)
	FindUsersBasicByIDs(ctx context.Context, tenantID string, ids []string) (map[string]UserBasic, error)
	CountUsersByPrimaryOrg(ctx context.Context, filter UserFilter) (map[string]int, error)
	List(ctx context.Context, filter UserFilter) ([]User, int64, error)
	ListAll(ctx context.Context, tenantID string) ([]User, error)
	ListBySource(ctx context.Context, tenantID string, source Source) ([]User, error)
	ListMemberships(ctx context.Context, tenantID, userID string) ([]Membership, error)
	ReplaceMemberships(ctx context.Context, tenantID, userID string, items []Membership) error
	BulkCreate(ctx context.Context, users []*User) error
	BulkCreateMemberships(ctx context.Context, items []Membership) error
	DeleteMembershipsByUserIDs(ctx context.Context, tenantID string, userIDs []string) error
	IsOrgLeader(ctx context.Context, tenantID, userID, orgID string) (bool, error)
}
