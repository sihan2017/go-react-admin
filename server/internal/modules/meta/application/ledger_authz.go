package application

import (
	"context"
	"net/http"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authz "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

const ledgerMenu = "menu:dyn_data"

const (
	listRecords  = "list"
	recordDetail = "detail"
	readSchema   = "schema"
	createRecord = "create"
	updateRecord = "update"
	deleteRecord = "delete"
)

func modelResource(def domain.ModelDef) string { return "dyn." + def.Name }

func ledgerEndpoint(def domain.ModelDef, operation string) string {
	// The definition ID prevents a recreated model from inheriting old endpoint grants.
	return modelResource(def) + "." + def.ID + "." + operation
}

// RegisterDynamicModelAuthz registers the actions and endpoints owned by a published model.
func RegisterDynamicModelAuthz(reg *authz.Registry, def domain.ModelDef) []string {
	resource := modelResource(def)
	english := def.DisplayNameEn
	if english == "" {
		english = def.DisplayName
	}
	reg.RegisterResourceType(authz.ResourceTypeDef{
		Name: resource, DisplayName: def.DisplayName, DisplayNameEn: english, Description: def.Description, Dynamic: true,
	})
	scopes := []authz.DataScope{authz.ScopeSelf, authz.ScopeOrgOnly, authz.ScopeOrgAndChildren, authz.ScopeCustomOrgs, authz.ScopeAll}
	actions := make([]string, 0, 3)
	for _, action := range []struct{ code, name, nameEn string }{
		{"read", "查看", "View"}, {"write", "维护", "Maintain"}, {"delete", "删除", "Delete"},
	} {
		code := resource + ":" + action.code
		actions = append(actions, code)
		reg.RegisterPermission(authz.PermissionDef{Code: code, Type: authz.PermAction,
			Name: action.name + " " + def.DisplayName, NameEn: action.nameEn + " " + english,
			ResourceType: resource, ParentCode: ledgerMenu, ScopeOptions: scopes})
	}
	for _, op := range []struct{ key, method, suffix, action, name, nameEn string }{
		{listRecords, http.MethodGet, "", "read", "查询列表", "List records"},
		{recordDetail, http.MethodGet, "/:id", "read", "查询详情", "Read record"},
		{readSchema, http.MethodGet, "/schema", "read", "读取台账结构", "Read schema"},
		{createRecord, http.MethodPost, "", "write", "新增记录", "Create record"},
		{updateRecord, http.MethodPut, "/:id", "write", "编辑记录", "Update record"},
		{deleteRecord, http.MethodDelete, "/:id", "delete", "删除记录", "Delete record"},
	} {
		reg.RegisterDynamicEndpoint(authz.Endpoint{Key: ledgerEndpoint(def, op.key), Method: op.method,
			Path: "/api/v1/dyn/" + def.Name + op.suffix, RouteTemplate: "/api/v1/dyn/:model" + op.suffix,
			Action: resource + ":" + op.action, ResourceType: resource,
			ScopeManaged: true}, def.DisplayName+" · "+op.name, english+" · "+op.nameEn, ledgerMenu)
	}
	return actions
}

func (s *MetaService) ledgerPlan(session *authzapp.Session, def domain.ModelDef, operation string) (authz.AccessPlan, error) {
	endpoint, registered := s.authz.Registry().Endpoint(ledgerEndpoint(def, operation))
	if !registered {
		return authz.AccessPlan{}, nil
	}
	return session.PlanEndpoint(endpoint)
}

func (s *MetaService) authorizeLedger(ctx context.Context, p principal.Principal, model, op string) (*domain.ModelDef, authz.AccessPlan, error) {
	def, err := s.requirePublishedModel(ctx, p.EffectiveTenant(), model)
	if err != nil {
		return nil, authz.AccessPlan{}, err
	}
	var plan authz.AccessPlan
	err = s.authz.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, _ int64) error {
		session, err := s.authz.Session(tx, p)
		if err != nil {
			return err
		}
		plan, err = s.ledgerPlan(session, *def, op)
		return err
	})
	if err != nil {
		return nil, authz.AccessPlan{}, err
	}
	if !plan.Admitted {
		return nil, authz.AccessPlan{}, apperr.Forbidden("ledger endpoint permission required")
	}
	return def, plan, nil
}

// ListLedgerModels returns published definitions only for admitted list endpoints.
// Record counts are returned by the scoped record list.
func (s *MetaService) ListLedgerModels(ctx context.Context, p principal.Principal) ([]domain.ModelDef, error) {
	models, err := s.repo.ListModelDefs(ctx, p.EffectiveTenant())
	if err != nil {
		return nil, err
	}
	allowed := make([]domain.ModelDef, 0, len(models))
	err = s.authz.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, _ int64) error {
		session, err := s.authz.Session(tx, p)
		if err != nil {
			return err
		}
		for _, model := range models {
			if model.Status != "published" {
				continue
			}
			plan, err := s.ledgerPlan(session, model, listRecords)
			if err != nil {
				return err
			}
			if plan.Admitted && len(plan.Branches) > 0 {
				allowed = append(allowed, model)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return allowed, nil
}

func (s *MetaService) GetLedgerSchema(ctx context.Context, p principal.Principal, model string) (*domain.ModelDef, error) {
	definition, plan, err := s.authorizeLedger(ctx, p, model, readSchema)
	if err == nil && len(plan.Branches) == 0 {
		err = apperr.Forbidden("ledger endpoint has no accessible scope")
	}
	return definition, err
}

func ledgerRow(rec *domain.Record) authz.Record {
	row := authz.Record{ID: rec.ID, OwnerID: rec.OwnerID}
	if rec.OrgID != nil {
		row.OrgID = *rec.OrgID
	}
	return row
}
