package bootstrap

import (
	"context"
	"strings"

	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

// InitialAdminInput contains the explicitly supplied first local account.
// Password is write-only and is never logged by the bootstrap operation.
type InitialAdminInput struct {
	Username    string
	DisplayName string
	Email       string
	Password    string
}

// BootstrapInitialAdmin creates the only initial super_admin and its root
// organization in an empty tenant. The authorization lock makes the emptiness
// check, account, membership, and role binding one atomic operation; any
// existing user makes the operation fail without creating fixtures.
func BootstrapInitialAdmin(ctx context.Context, app *App, input InitialAdminInput) error {
	username := strings.TrimSpace(input.Username)
	if username == "" || input.Password == "" {
		return apperr.Validation("an explicit initial administrator username and password are required")
	}
	return app.Authz.Service.WithAuthorizationLock(ctx, "default", true, func(tx context.Context, _ int64) error {
		_, total, err := app.Orgs.Users.ListUsers(tx, orgdomain.UserFilter{TenantID: "default", Limit: 1})
		if err != nil {
			return err
		}
		if total != 0 {
			return apperr.Conflict("an initial administrator already exists")
		}

		rootID := ""
		orgs, err := app.Orgs.Orgs.ListOrgs(tx, "default")
		if err != nil {
			return err
		}
		for _, org := range orgs {
			if org.Code == "ROOT" {
				rootID = org.ID
				break
			}
		}
		if rootID == "" {
			root, err := app.Orgs.Orgs.CreateOrg(tx, orgapp.CreateOrgInput{
				TenantID: "default", Code: "ROOT", Name: "默认总公司", SortOrder: 1,
			})
			if err != nil {
				return err
			}
			rootID = root.ID
		}

		user, err := app.Orgs.Users.CreateUser(tx, orgapp.CreateUserInput{
			TenantID: "default", Username: username, DisplayName: strings.TrimSpace(input.DisplayName),
			Email: strings.TrimSpace(input.Email), Password: input.Password, PrimaryOrgID: &rootID,
		})
		if err != nil {
			return err
		}
		return app.Authz.Service.EnsureSubjectHasRoleCode(tx, "default", principal.KindUser, user.ID, authzdomain.RoleSuperAdmin)
	})
}
