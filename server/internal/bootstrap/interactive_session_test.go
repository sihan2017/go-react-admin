package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func TestInteractiveSessionSurvivesRefreshAndRevokesOlderAccessTokens(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	ctx := context.Background()
	configPath := filepath.Join(t.TempDir(), "interactive.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: debug
web:
  embed: false
auth:
  issuer: http://localhost:18026
  op_crypto_secret: '0123456789-test-interactive-v1'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(ctx, configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(ctx) })

	const password = "Interactive-test-password-42"
	user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
		TenantID: "default", Username: "interactive_user", DisplayName: "Interactive User", Password: password,
	})
	if err != nil {
		t.Fatal(err)
	}
	pair, _, err := app.IAM.Service.Login(ctx, "default", user.Username, password, "admin-web")
	if err != nil {
		t.Fatal(err)
	}
	if pair.SessionID == "" {
		t.Fatal("interactive login did not return its stable login session")
	}
	session, err := app.IAM.Service.GetLoginSession(ctx, "default", pair.SessionID)
	if err != nil || session == nil || session.UserID != user.ID || session.Status != "active" {
		t.Fatalf("unexpected login session: %+v, %v", session, err)
	}
	verified, err := app.IAM.Service.Verifier().VerifyToken(ctx, pair.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if verified.SessionID != pair.SessionID {
		t.Fatalf("token sid %q does not match pair %q", verified.SessionID, pair.SessionID)
	}

	refreshed, err := app.IAM.Service.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.SessionID != pair.SessionID {
		t.Fatalf("refresh changed sid from %q to %q", pair.SessionID, refreshed.SessionID)
	}
	refreshedPrincipal, err := app.IAM.Service.Verifier().VerifyToken(ctx, refreshed.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.IAM.Service.Logout(ctx, refreshedPrincipal.TokenID, refreshedPrincipal.SessionID, refreshed.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if !app.IAM.Service.IsCredentialRevoked(ctx, verified.TokenID, verified.SessionID) {
		t.Fatal("older access token from the same login session was not revoked")
	}
	if _, err := app.IAM.Service.Refresh(ctx, refreshed.RefreshToken); err == nil {
		t.Fatal("refresh succeeded after unified logout")
	}
	session, err = app.IAM.Service.GetLoginSession(ctx, "default", pair.SessionID)
	if err != nil || session == nil || session.Status != "revoked" {
		t.Fatalf("login session was not persistently revoked: %+v, %v", session, err)
	}

	delegated, _, err := app.IAM.Service.TokenExchange(ctx, principal.Principal{
		Kind: principal.KindUser, ID: user.ID, TenantID: "default", ClientID: "admin-web",
	}, application.TokenExchangeInput{TargetKind: principal.KindAgent, SubjectID: "agent-interactive-test"})
	if err != nil {
		t.Fatal(err)
	}
	machinePrincipal, err := app.IAM.Service.Verifier().VerifyToken(ctx, delegated.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if machinePrincipal.SessionID != "" {
		t.Fatalf("machine token unexpectedly joined browser session %q", machinePrincipal.SessionID)
	}
}
