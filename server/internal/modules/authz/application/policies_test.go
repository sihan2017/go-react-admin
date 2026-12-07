package application

import (
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
)

func TestValidatePolicyUsesRegisteredFieldWriteActions(t *testing.T) {
	const resource = "support.ticket"
	const field = "support.ticket.subject"
	const update = "support:ticket:update"
	const deleteAction = "support:ticket:delete"
	reg := domain.NewRegistry()
	reg.RegisterPermission(
		domain.PermissionDef{Code: update, Type: domain.PermAction, ResourceType: resource, ScopeOptions: []domain.DataScope{domain.ScopeAll}},
		domain.PermissionDef{Code: deleteAction, Type: domain.PermAction, ResourceType: resource},
	)
	ep := domain.Endpoint{Key: "support.ticket.update", Method: "PUT", Path: "/api/v1/tickets/:id", Action: update, ResourceType: resource, ScopeManaged: true}
	reg.RegisterEndpoint(ep, "Update ticket", "menu:tickets")
	reg.RegisterFields(domain.FieldDef{Key: field, ResourceType: resource, ParentCode: "menu:tickets", WriteActions: []string{update}})
	service := &AuthzService{registry: reg}
	policy := domain.RolePolicy{
		Permissions: []string{update, deleteAction, ep.Permission()},
		DataRules:   []domain.DataRule{{ResourceType: resource, Action: update, Scope: domain.ScopeAll}},
		FieldRules:  []domain.FieldRule{{Key: field, ReadMode: domain.FieldPlain, WriteActions: []string{update}}},
	}
	if err := service.validatePolicy(t.Context(), "default", policy); err != nil {
		t.Fatalf("rejects registered action: %v", err)
	}
	policy.FieldRules[0].WriteActions = []string{deleteAction}
	if err := service.validatePolicy(t.Context(), "default", policy); err == nil {
		t.Fatal("allows write action that the field did not register")
	}
}
