package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

type UserService struct {
	users domain.UserRepository
	uow   uow.UnitOfWork
}

func NewUserService(users domain.UserRepository, u uow.UnitOfWork) *UserService {
	return &UserService{users: users, uow: u}
}

type CreateUserInput struct {
	TenantID     string
	Code         string
	Username     string
	DisplayName  string
	Gender       domain.Gender
	Email        string
	Phone        string
	Title        string
	AvatarURL    string
	Password     string
	PrimaryOrgID *string
	PositionID   *string
	Source       domain.Source
	ExternalID   string
	Ext          map[string]any
}

func (s *UserService) CreateUser(ctx context.Context, in CreateUserInput) (*domain.User, error) {
	if in.TenantID == "" {
		in.TenantID = "default"
	}
	if strings.TrimSpace(in.Username) == "" {
		return nil, apperr.Validation("username is required")
	}
	if existing, err := s.users.FindByUsername(ctx, in.TenantID, in.Username); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.Conflict("username already exists")
	}
	id := uuid.NewString()
	code := strings.TrimSpace(in.Code)
	if code == "" {
		code = "EMP-" + strings.ToUpper(id[:6])
	} else if existing, err := s.users.FindByCode(ctx, in.TenantID, code); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.Conflict("employee code already exists")
	}

	src := in.Source
	if src == "" {
		src = domain.SourceLocal
	}
	gender := in.Gender
	if gender == "" {
		gender = domain.GenderUnknown
	}
	avatarURL := in.AvatarURL
	if avatarURL == "" {
		avatarURL = "/api/v1/avatar/" + code
	}

	now := time.Now().UTC()
	u := &domain.User{
		ID:           id,
		TenantID:     in.TenantID,
		Code:         code,
		Username:     in.Username,
		DisplayName:  in.DisplayName,
		Gender:       gender,
		Email:        in.Email,
		Phone:        in.Phone,
		Title:        in.Title,
		AvatarURL:    avatarURL,
		Status:       domain.StatusActive,
		PrimaryOrgID: in.PrimaryOrgID,
		Source:       src,
		ExternalID:   in.ExternalID,
		Ext:          in.Ext,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	if in.Password != "" {
		if err := u.SetPassword(in.Password); err != nil {
			return nil, err
		}
	}
	err := s.uow.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.users.Create(txCtx, u); err != nil {
			return err
		}
		if u.PrimaryOrgID != nil && *u.PrimaryOrgID != "" {
			return s.users.ReplaceMemberships(txCtx, u.TenantID, u.ID, []domain.Membership{{
				ID:         uuid.NewString(),
				TenantID:   u.TenantID,
				UserID:     u.ID,
				OrgID:      *u.PrimaryOrgID,
				PositionID: in.PositionID,
				IsPrimary:  true,
				Source:     src,
				CreatedAt:  now,
			}})
		}
		return nil
	})
	return u, err
}

type UpdateUserInput struct {
	SyncConfigID *string
	TenantID     string
	ID           string
	Code         *string
	DisplayName  *string
	Gender       *domain.Gender
	Email        *string
	Phone        *string
	Title        *string
	AvatarURL    *string
	Status       *domain.Status
	PrimaryOrgID *string
	Ext          map[string]any
}

func (s *UserService) UpdateUser(ctx context.Context, in UpdateUserInput) (*domain.User, error) {
	u, err := s.users.FindByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("user not found")
	}
	if in.Code != nil && strings.TrimSpace(*in.Code) != "" && *in.Code != u.Code {
		if existing, err := s.users.FindByCode(ctx, in.TenantID, *in.Code); err != nil {
			return nil, err
		} else if existing != nil && existing.ID != u.ID {
			return nil, apperr.Conflict("employee code already exists")
		}
		u.Code = strings.TrimSpace(*in.Code)
	}
	if in.DisplayName != nil {
		u.DisplayName = *in.DisplayName
	}
	if in.Gender != nil {
		u.Gender = *in.Gender
	}
	if in.Email != nil {
		u.Email = *in.Email
	}
	if in.Phone != nil {
		u.Phone = *in.Phone
	}
	if in.Title != nil {
		u.Title = *in.Title
	}
	if in.AvatarURL != nil {
		u.AvatarURL = *in.AvatarURL
	}
	if in.Status != nil {
		u.Status = *in.Status
	}
	if in.PrimaryOrgID != nil {
		if *in.PrimaryOrgID == "" {
			u.PrimaryOrgID = nil
		} else {
			u.PrimaryOrgID = in.PrimaryOrgID
		}
	}
	if in.SyncConfigID != nil {
		u.SyncConfigID = *in.SyncConfigID
	}
	if in.Ext != nil {
		u.Ext = in.Ext
	}
	u.UpdatedAt = time.Now().UTC()
	if err := s.users.Update(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// BatchStatusResult reports which accounts changed and which were skipped.
type BatchStatusResult struct {
	Updated []string          `json:"updated"`
	Skipped []BatchStatusSkip `json:"skipped"`
}

type BatchStatusSkip struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// BatchUpdateStatus enables or disables many accounts in one statement.
// The acting account is never allowed to disable itself.
func (s *UserService) BatchUpdateStatus(ctx context.Context, tenantID string, ids []string, status domain.Status, actorUserID string) (*BatchStatusResult, error) {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return nil, apperr.Validation("status must be 'active' or 'disabled'")
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil, apperr.Validation("select at least one account")
	}
	if len(unique) > 200 {
		return nil, apperr.Validation("at most 200 accounts per batch")
	}

	result := &BatchStatusResult{Updated: []string{}, Skipped: []BatchStatusSkip{}}
	if status == domain.StatusDisabled && actorUserID != "" && seen[actorUserID] {
		delete(seen, actorUserID)
		result.Skipped = append(result.Skipped, BatchStatusSkip{ID: actorUserID, Reason: "cannot disable the current account"})
	}

	targets := make([]string, 0, len(seen))
	for _, id := range unique {
		if seen[id] {
			targets = append(targets, id)
		}
	}
	if len(targets) == 0 {
		return result, nil
	}

	affected, err := s.users.UpdateStatusBatch(ctx, tenantID, targets, status)
	if err != nil {
		return nil, err
	}
	result.Updated = targets
	if affected < int64(len(targets)) {
		// Some ids did not exist in this tenant; report the delta without extra round-trips.
		missing := int64(len(targets)) - affected
		result.Skipped = append(result.Skipped, BatchStatusSkip{
			ID:     "*",
			Reason: fmt.Sprintf("%d account(s) not found in tenant", missing),
		})
	}
	return result, nil
}

func (s *UserService) ResetPassword(ctx context.Context, tenantID, userID, newPassword string) error {
	if len(newPassword) < 8 {
		return apperr.Validation("password must be at least 8 characters")
	}
	u, err := s.users.FindByID(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if u == nil {
		return apperr.NotFound("user not found")
	}
	if err := u.SetPassword(newPassword); err != nil {
		return err
	}
	u.UpdatedAt = time.Now().UTC()
	return s.users.Update(ctx, u)
}

// ChangePassword verifies currentPassword (when set) before updating to newPassword.
func (s *UserService) ChangePassword(ctx context.Context, tenantID, userID, currentPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return apperr.Validation("new password must be at least 6 characters")
	}
	u, err := s.users.FindByID(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if u == nil {
		return apperr.NotFound("user not found")
	}
	if u.PasswordHash != "" && !u.CheckPassword(currentPassword) {
		return apperr.Unauthorized("invalid current password")
	}
	if err := u.SetPassword(newPassword); err != nil {
		return err
	}
	u.UpdatedAt = time.Now().UTC()
	return s.users.Update(ctx, u)
}

func (s *UserService) GetByID(ctx context.Context, tenantID, id string) (*domain.User, error) {
	return s.users.FindByID(ctx, tenantID, id)
}

func (s *UserService) FindByUsername(ctx context.Context, tenantID, username string) (*domain.User, error) {
	return s.users.FindByUsername(ctx, tenantID, username)
}

func (s *UserService) FindByEmail(ctx context.Context, tenantID, email string) (*domain.User, error) {
	return s.users.FindByEmail(ctx, tenantID, email)
}

func (s *UserService) FindByExternalID(ctx context.Context, tenantID, extID string) (*domain.User, error) {
	return s.users.FindByExternalID(ctx, tenantID, extID)
}

func (s *UserService) FindUsersBasicByIDs(ctx context.Context, tenantID string, ids []string) (map[string]domain.UserBasic, error) {
	return s.users.FindUsersBasicByIDs(ctx, tenantID, ids)
}

func (s *UserService) ListUsers(ctx context.Context, f domain.UserFilter) ([]domain.User, int64, error) {
	return s.users.List(ctx, f)
}

func (s *UserService) ListBySource(ctx context.Context, tenantID string, src domain.Source) ([]domain.User, error) {
	return s.users.ListBySource(ctx, tenantID, src)
}

// ListAll loads every user of a tenant (directory sync pre-resolution).
func (s *UserService) ListAll(ctx context.Context, tenantID string) ([]domain.User, error) {
	return s.users.ListAll(ctx, tenantID)
}

// BulkCreateSyncedUsers batch-inserts directory users (multi-row statements).
func (s *UserService) BulkCreateSyncedUsers(ctx context.Context, users []*domain.User) error {
	return s.users.BulkCreate(ctx, users)
}

// BulkCreateMemberships batch-inserts memberships.
func (s *UserService) BulkCreateMemberships(ctx context.Context, items []domain.Membership) error {
	return s.users.BulkCreateMemberships(ctx, items)
}

// DeleteMembershipsByUserIDs bulk-removes all memberships of the given users.
func (s *UserService) DeleteMembershipsByUserIDs(ctx context.Context, tenantID string, userIDs []string) error {
	return s.users.DeleteMembershipsByUserIDs(ctx, tenantID, userIDs)
}

func (s *UserService) ListMemberships(ctx context.Context, tenantID, userID string) ([]domain.Membership, error) {
	return s.users.ListMemberships(ctx, tenantID, userID)
}

func (s *UserService) ReplaceMemberships(ctx context.Context, tenantID, userID string, items []domain.Membership) error {
	return s.users.ReplaceMemberships(ctx, tenantID, userID, items)
}

func (s *UserService) IsOrgLeader(ctx context.Context, tenantID, userID, orgID string) (bool, error) {
	return s.users.IsOrgLeader(ctx, tenantID, userID, orgID)
}

func (s *UserService) TouchLastLogin(ctx context.Context, tenantID, userID string) error {
	u, err := s.users.FindByID(ctx, tenantID, userID)
	if err != nil || u == nil {
		return err
	}
	now := time.Now().UTC()
	u.LastLoginAt = &now
	return s.users.Update(ctx, u)
}

func (s *UserService) UpsertSyncedUser(ctx context.Context, u *domain.User) (created bool, err error) {
	existing, err := s.users.FindByExternalID(ctx, u.TenantID, u.ExternalID)
	if err != nil {
		return false, err
	}
	if existing == nil && u.Username != "" {
		existing, err = s.users.FindByUsername(ctx, u.TenantID, u.Username)
		if err != nil {
			return false, err
		}
	}
	if existing == nil {
		if u.Code == "" {
			u.Code = u.ExternalID
		}
		if u.AvatarURL == "" {
			u.AvatarURL = "/api/v1/avatar/" + u.Code
		}
		if err := s.users.Create(ctx, u); err != nil {
			return false, err
		}
		return true, nil
	}
	u.ID = existing.ID
	if u.Code == "" {
		u.Code = existing.Code
	}
	if u.AvatarURL == "" {
		u.AvatarURL = existing.AvatarURL
	}
	u.PasswordHash = existing.PasswordHash // preserve local password if set
	u.CreatedAt = existing.CreatedAt
	return false, s.users.Update(ctx, u)
}
