package domain

import (
	"context"
	"testing"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

type memRoleRepo struct {
	bindings map[string][]BindingWithRole
}

func (m *memRoleRepo) SyncPermissions(context.Context, []PermissionDef) error { return nil }
func (m *memRoleRepo) ListPermissions(context.Context) ([]PermissionDef, error) {
	return nil, nil
}
func (m *memRoleRepo) CreateRole(context.Context, *Role) error          { return nil }
func (m *memRoleRepo) UpdateRole(context.Context, *Role) error          { return nil }
func (m *memRoleRepo) DeleteRole(context.Context, string, string) error { return nil }
func (m *memRoleRepo) FindRoleByID(context.Context, string, string) (*Role, error) {
	return nil, nil
}
func (m *memRoleRepo) FindRoleByCode(context.Context, string, string) (*Role, error) {
	return nil, nil
}
func (m *memRoleRepo) ListRoles(context.Context, string) ([]Role, error) { return nil, nil }
func (m *memRoleRepo) ReplaceRolePermissions(context.Context, string, []string) error {
	return nil
}
func (m *memRoleRepo) CreateBinding(context.Context, *RoleBinding) error        { return nil }
func (m *memRoleRepo) BulkCreateBindings(context.Context, []*RoleBinding) error { return nil }
func (m *memRoleRepo) DeleteBinding(context.Context, string, string) error      { return nil }
func (m *memRoleRepo) ListBindingsByRole(context.Context, string, string) ([]RoleBinding, error) {
	return nil, nil
}
func (m *memRoleRepo) ListBindingsByRolePaged(context.Context, string, string, int, int) ([]RoleBinding, int64, error) {
	return nil, 0, nil
}
func (m *memRoleRepo) ListRoleCodesBySubjects(context.Context, string, principal.Kind, []string) (map[string][]string, error) {
	return map[string][]string{}, nil
}
func (m *memRoleRepo) ListBindingsBySubject(_ context.Context, _ string, kind principal.Kind, id string) ([]BindingWithRole, error) {
	return m.bindings[string(kind)+":"+id], nil
}

type fakeOrgReader struct {
	subtrees map[string][]string
	leaders  map[string]bool
}

func (f fakeOrgReader) ListSubtreeIDs(_ context.Context, _, orgID string) ([]string, error) {
	return f.subtrees[orgID], nil
}
func (f fakeOrgReader) IsOrgLeader(_ context.Context, _, userID, orgID string) (bool, error) {
	return f.leaders[userID+":"+orgID], nil
}

func TestPipelineAuthorizer_SuperAdminAndAgentDelegation(t *testing.T) {
	ctx := context.Background()
	repo := &memRoleRepo{
		bindings: map[string][]BindingWithRole{
			"user:u-super": {
				{Role: Role{Code: RoleSuperAdmin, Status: "active", DataScope: ScopeAll}},
			},
			"user:u-regular": {
				{Role: Role{Code: "user", Status: "active", DataScope: ScopeSelf, Permissions: []string{"org:user:read"}}},
			},
			"agent:agent-1": {
				{Role: Role{Code: "agent_ops", Status: "active", DataScope: ScopeAll, Permissions: []string{"org:user:read", "org:user:write"}}},
			},
		},
	}
	orgs := fakeOrgReader{
		subtrees: map[string][]string{"org-root": {"org-root", "org-child"}},
		leaders:  map[string]bool{"u-regular:org-child": true},
	}
	authz := NewPipelineAuthorizer(repo, orgs, OwnerRelationRule{}, NewOrgLeaderRelationRule(orgs))

	// 1. super_admin short-circuits
	dec, err := authz.Check(ctx, principal.Principal{Kind: principal.KindUser, ID: "u-super"}, "org:user:delete", ResourceRef{Type: "org.user", ID: "any"})
	if err != nil || !dec.Allowed || dec.MatchedRole != RoleSuperAdmin {
		t.Fatalf("expected super_admin allowed, got %+v err=%v", dec, err)
	}

	// 2. Agent acting on behalf of u-regular cannot exceed u-regular's permissions (intersection!)
	agentPrincipal := principal.Principal{
		Kind:   principal.KindAgent,
		ID:     "agent-1",
		Scopes: []string{"org:user:read", "org:user:write"},
		Actor:  &principal.Principal{Kind: principal.KindUser, ID: "u-regular"},
	}
	decRead, _ := authz.Check(ctx, agentPrincipal, "org:user:read", ResourceRef{Type: "org.user", ID: "u-regular"})
	if !decRead.Allowed {
		t.Fatalf("expected delegated read allowed, got %+v", decRead)
	}
	decWrite, _ := authz.Check(ctx, agentPrincipal, "org:user:write", ResourceRef{Type: "org.user", ID: "other"})
	if decWrite.Allowed {
		t.Fatalf("expected delegated write denied because delegator lacks org:user:write, got %+v", decWrite)
	}

	// 3. Relation rule: u-regular is org leader of org-child -> allowed on resource in org-child
	decLeader, _ := authz.Check(ctx, principal.Principal{Kind: principal.KindUser, ID: "u-regular"}, "org:user:update", ResourceRef{
		Type:  "org.user",
		ID:    "someone",
		Attrs: map[string]string{"org_id": "org-child"},
	})
	if !decLeader.Allowed || decLeader.MatchedRule != "relation:org_leader" {
		t.Fatalf("expected org_leader relation rule allowed, got %+v", decLeader)
	}

	// 4. Scoped token constraints: expired or wrong IP or wrong resource denied
	past := time.Now().Add(-time.Minute)
	decExp, _ := authz.Check(ctx, principal.Principal{
		Kind:        principal.KindScopedToken,
		ID:          "tok-1",
		Constraints: principal.Constraints{ExpiresAt: &past},
		Actor:       &principal.Principal{Kind: principal.KindUser, ID: "u-super"},
	}, "org:user:read", ResourceRef{Type: "org.user", ID: "1"})
	if decExp.Allowed {
		t.Fatalf("expected expired scoped token denied")
	}

	future := time.Now().Add(time.Hour)
	decRes, _ := authz.Check(ctx, principal.Principal{
		Kind:        principal.KindScopedToken,
		ID:          "tok-2",
		Scopes:      []string{"org:user:read"},
		Constraints: principal.Constraints{ExpiresAt: &future, AllowedIPs: []string{"10.0.0.0/8"}, AllowedResources: []string{"org.user:42"}},
		SourceIP:    "10.1.2.3",
		Actor:       &principal.Principal{Kind: principal.KindUser, ID: "u-super"},
	}, "org:user:read", ResourceRef{Type: "org.user", ID: "42"})
	if !decRes.Allowed {
		t.Fatalf("expected constrained scoped token allowed for matching resource/ip, got %+v", decRes)
	}
	decWrongRes, _ := authz.Check(ctx, principal.Principal{
		Kind:        principal.KindScopedToken,
		ID:          "tok-2",
		Scopes:      []string{"org:user:read"},
		Constraints: principal.Constraints{ExpiresAt: &future, AllowedIPs: []string{"10.0.0.0/8"}, AllowedResources: []string{"org.user:42"}},
		SourceIP:    "10.1.2.3",
		Actor:       &principal.Principal{Kind: principal.KindUser, ID: "u-super"},
	}, "org:user:read", ResourceRef{Type: "org.user", ID: "99"})
	if decWrongRes.Allowed {
		t.Fatalf("expected constrained scoped token denied for non-matching resource")
	}
}
