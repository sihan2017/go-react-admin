package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
)

type SyncDirectory struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type SyncDirectoryReader interface {
	Directory(ctx context.Context, tenant, id string) (*SyncDirectory, error)
	ListDirectories(ctx context.Context, tenant string) ([]SyncDirectory, error)
}

func (s *IAMService) SetSyncDirectoryReader(reader SyncDirectoryReader) { s.directories = reader }

func (s *IAMService) directory(ctx context.Context, tenant, id string) (*SyncDirectory, error) {
	if s.directories == nil {
		return nil, apperr.Internal("sync directory reader unavailable", nil)
	}
	return s.directories.Directory(ctx, tenant, id)
}

func (s *IAMService) ListSyncDirectories(ctx context.Context, tenant string) ([]SyncDirectory, error) {
	if s.directories == nil {
		return nil, apperr.Internal("sync directory reader unavailable", nil)
	}
	return s.directories.ListDirectories(ctx, tenant)
}

func (s *IAMService) resolveSSOUser(ctx context.Context, tenant string, connector *domain.SSOConnector, claims *domain.ExternalUserInfo) (*orgdomain.User, error) {
	if strings.TrimSpace(claims.Subject) == "" {
		return nil, apperr.Unauthorized("identity provider returned no stable subject")
	}
	var user *orgdomain.User
	// Serialize the initial identity binding and any provisioning against concurrent callbacks and directory imports.
	err := s.authz.WithAuthorizationLock(ctx, tenant, true, func(tx context.Context, _ int64) error {
		current, err := s.repo.FindSSOConnectorByID(tx, tenant, connector.ID)
		if err != nil {
			return err
		}
		if current == nil || !current.Enabled || !current.UpdatedAt.Equal(connector.UpdatedAt) {
			return apperr.Forbidden("enterprise login configuration changed; retry login")
		}
		link, err := s.repo.FindExternalIdentity(tx, tenant, connector.ID, claims.Subject)
		if err != nil {
			return err
		}
		var candidate *orgdomain.User
		if connector.SyncConfigID != "" {
			directory, err := s.directory(tx, tenant, connector.SyncConfigID)
			if err != nil {
				return err
			}
			if directory == nil {
				return apperr.Forbidden("the bound directory no longer exists")
			}
			if id := strings.TrimSpace(claims.ExternalID); id != "" {
				candidate, err = s.users.FindByExternalID(tx, tenant, id)
				if err != nil {
					return err
				}
			}
		}
		if syncedSSOCandidate(connector.SyncConfigID, candidate) {
			if link != nil && link.UserID != candidate.ID {
				return apperr.Forbidden("directory identity conflicts with an existing login binding")
			}
			user = candidate
		} else if connector.AutoCreateUser {
			if link != nil {
				user, err = s.users.GetByID(tx, tenant, link.UserID)
				if err != nil {
					return err
				}
				if user == nil || user.Source != orgdomain.SourceSSO {
					return apperr.Forbidden("sso user has not been synced from the bound directory")
				}
			} else {
				if err := s.authz.ValidateBaseRole(tx, tenant); err != nil {
					return err
				}
				user, err = s.users.CreateUser(tx, orgapp.CreateUserInput{TenantID: tenant, Username: claims.Username,
					DisplayName: claims.DisplayName, Email: claims.Email, Phone: claims.Phone, Source: orgdomain.SourceSSO})
				if err != nil {
					return err
				}
				if _, err = s.authz.BindRole(tx, authzapp.BindRoleInput{TenantID: tenant, SubjectID: user.ID,
					RoleCode: authzdomain.RoleUser, Source: "sso"}); err != nil {
					return err
				}
			}
		} else {
			return apperr.Forbidden("sso user has not been synced from the bound directory")
		}
		if !user.IsActive() {
			return apperr.Forbidden("account disabled")
		}
		if link != nil {
			return nil
		}
		now := time.Now().UTC()
		return s.repo.SaveExternalIdentity(tx, &domain.ExternalIdentity{ID: uuid.NewString(), TenantID: tenant,
			ConnectorID: connector.ID, ExternalSub: claims.Subject, UserID: user.ID, RawClaims: claims.RawClaims,
			CreatedAt: now, UpdatedAt: now})
	})
	return user, err
}

func syncedSSOCandidate(configID string, user *orgdomain.User) bool {
	return configID != "" && user != nil && user.Source == orgdomain.SourceSync && user.SyncConfigID == configID
}
