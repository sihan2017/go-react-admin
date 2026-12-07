package http

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authz "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type personnelCapabilities struct {
	Update        bool                         `json:"update"`
	Transfer      bool                         `json:"transfer"`
	ChangeStatus  bool                         `json:"change_status"`
	ResetPassword bool                         `json:"reset_password"`
	Fields        map[string]authz.FieldAccess `json:"fields"`
}

var personnelFields = []string{"org.user.phone", "org.user.email"}

type personnelActions struct {
	edit, transfer, status, password authz.AccessPlan
	editButton                       bool
}

func relatedActions(session *authzapp.Session) (personnelActions, error) {
	out := personnelActions{editButton: session.HasPermission("ui:users:edit_button")}
	for _, item := range []struct {
		key  string
		plan *authz.AccessPlan
	}{
		{application.PersonnelUpdate, &out.edit}, {application.PersonnelTransfer, &out.transfer},
		{application.PersonnelStatus, &out.status}, {application.PersonnelPassword, &out.password},
	} {
		plan, err := session.Plan(item.key)
		if err != nil {
			return out, err
		}
		*item.plan = plan
	}
	return out, nil
}

func redact(value string, mode authz.ReadMode, email bool) *string {
	switch mode {
	case authz.FieldPlain:
		return &value
	case authz.FieldMasked:
		if email && value != "" {
			_, domain, ok := strings.Cut(value, "@")
			value = "***"
			if ok {
				value += "@" + domain
			}
		} else if value != "" {
			runes := []rune(value)
			if len(runes) < 8 {
				value = "****"
			} else {
				value = string(runes[:3]) + "****" + string(runes[len(runes)-4:])
			}
		}
		return &value
	default:
		return nil
	}
}

func personnelDTO(u domain.User, roles []string, orgs map[string]domain.Organization, read authz.AccessPlan, actions personnelActions) userDTO {
	out := toUserDTO(u, roles, orgs)
	row := application.UserRecord(&u)
	caps := &personnelCapabilities{Update: actions.editButton && actions.edit.Allows(row), Transfer: actions.transfer.Allows(row),
		ChangeStatus: actions.status.Allows(row), ResetPassword: actions.password.Allows(row), Fields: map[string]authz.FieldAccess{}}
	for _, key := range personnelFields {
		value := read.Field(row, key)
		value.Writable = actions.edit.Field(row, key).Writable
		caps.Fields[key] = value
	}
	out.Phone = redact(u.Phone, caps.Fields["org.user.phone"].ReadMode, false)
	out.Email = redact(u.Email, caps.Fields["org.user.email"].ReadMode, true)
	out.Capabilities = caps
	return out
}

func (h *Handler) projectPersonnel(ctx context.Context, tenant string, users []domain.User, access authzhttp.EndpointAccess) ([]userDTO, error) {
	actions, err := relatedActions(access.Session)
	if err != nil {
		return nil, err
	}
	orgs, err := h.orgs.ListOrgs(ctx, tenant)
	if err != nil {
		return nil, err
	}
	orgMap := buildOrgLookup(orgs)
	var roles map[string][]string
	if access.Session.HasPermission(authzapp.BindingRead) {
		ids := make([]string, 0, len(users))
		for _, u := range users {
			ids = append(ids, u.ID)
		}
		roles, err = h.authz.ListRoleCodesBySubjects(ctx, tenant, principal.KindUser, ids)
		if err != nil {
			return nil, err
		}
	}
	out := make([]userDTO, 0, len(users))
	for _, u := range users {
		out = append(out, personnelDTO(u, roles[u.ID], orgMap, access.Plan, actions))
	}
	return out, nil
}

func (h *Handler) listUsers(c *gin.Context) {
	ctx := c.Request.Context()
	access := authzhttp.CurrentEndpointAccess(ctx)
	tenant := principal.MustFromContext(ctx).EffectiveTenant()
	var page response.PageQuery
	if err := c.ShouldBindQuery(&page); err != nil {
		response.Fail(c, apperr.BadRequest("invalid pagination"))
		return
	}
	page.Normalize()
	filter := domain.UserFilter{TenantID: tenant, Offset: page.Offset(), Limit: page.PageSize, Keyword: page.Keyword,
		Status: c.Query("status"), Source: c.Query("source"), Gender: c.Query("gender"), RoleCode: c.Query("role_code")}
	if filter.RoleCode != "" && !access.Session.HasPermission(authzapp.BindingRead) {
		response.Fail(c, apperr.Forbidden("role binding permission required"))
		return
	}
	if org := c.Query("org_id"); org != "" {
		filter.RequestedOrgIDs = []string{org}
		if c.DefaultQuery("include_children", "true") != "false" {
			children, err := h.orgs.ListSubtreeIDs(ctx, tenant, org)
			if err != nil {
				response.Fail(c, err)
				return
			}
			filter.RequestedOrgIDs = append(filter.RequestedOrgIDs, children...)
		}
	}
	users, total, err := h.personnel.List(ctx, filter, access.Plan)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items, err := h.projectPersonnel(ctx, tenant, users, access)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, response.PageResult[userDTO]{Items: items, Total: total, Page: page.Page, PageSize: page.PageSize})
}

func (h *Handler) getUser(c *gin.Context) {
	ctx := c.Request.Context()
	access := authzhttp.CurrentEndpointAccess(ctx)
	tenant := principal.MustFromContext(ctx).EffectiveTenant()
	user, err := h.personnel.Detail(ctx, tenant, c.Param("id"), access.Plan)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items, err := h.projectPersonnel(ctx, tenant, []domain.User{*user}, access)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items[0])
}

func (h *Handler) personnelStats(c *gin.Context) {
	ctx := c.Request.Context()
	stats, err := h.personnel.Stats(ctx, principal.MustFromContext(ctx).EffectiveTenant(), authzhttp.CurrentEndpointAccess(ctx).Plan)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, stats)
}

func bindPersonnelInput(c *gin.Context, dst any) ([]string, error) {
	raw, err := c.GetRawData()
	if err != nil {
		return nil, apperr.BadRequest("invalid request body")
	}
	var submitted map[string]json.RawMessage
	if err := json.Unmarshal(raw, &submitted); err != nil || submitted == nil {
		return nil, apperr.BadRequest("invalid request body")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return nil, apperr.BadRequest("invalid or unsupported field in request")
	}
	if err := binding.Validator.ValidateStruct(dst); err != nil {
		return nil, apperr.Validation(err.Error())
	}
	var fields []string
	for _, name := range []string{"phone", "email"} {
		for submittedKey, value := range submitted {
			if strings.EqualFold(submittedKey, name) {
				if name != submittedKey || string(value) == "null" {
					return nil, apperr.Validation("invalid field value")
				}
				fields = append(fields, "org.user."+name)
			}
		}
	}
	return fields, nil
}

func (h *Handler) createUser(c *gin.Context) {
	var req struct {
		Code         string        `json:"code"`
		Username     string        `json:"username" binding:"required"`
		DisplayName  string        `json:"display_name"`
		Gender       domain.Gender `json:"gender"`
		Email        string        `json:"email"`
		Phone        string        `json:"phone"`
		Title        string        `json:"title"`
		AvatarURL    string        `json:"avatar_url"`
		Password     string        `json:"password" binding:"required"`
		PrimaryOrgID *string       `json:"primary_org_id" binding:"required"`
		PositionID   *string       `json:"position_id"`
	}
	fields, err := bindPersonnelInput(c, &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	u, err := h.personnel.Create(ctx, principal.MustFromContext(ctx), application.CreateUserInput{Code: req.Code, Username: req.Username,
		DisplayName: req.DisplayName, Gender: req.Gender, Email: req.Email, Phone: req.Phone, Title: req.Title, AvatarURL: req.AvatarURL,
		Password: req.Password, PrimaryOrgID: req.PrimaryOrgID, PositionID: req.PositionID}, fields)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, gin.H{"id": u.ID})
}

func (h *Handler) updateUser(c *gin.Context) {
	var req struct {
		Code        *string        `json:"code"`
		DisplayName *string        `json:"display_name"`
		Gender      *domain.Gender `json:"gender"`
		Email       *string        `json:"email"`
		Phone       *string        `json:"phone"`
		Title       *string        `json:"title"`
		AvatarURL   *string        `json:"avatar_url"`
	}
	fields, err := bindPersonnelInput(c, &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	if err := h.personnel.Update(ctx, principal.MustFromContext(ctx), c.Param("id"), application.UpdateUserInput{Code: req.Code,
		DisplayName: req.DisplayName, Gender: req.Gender, Email: req.Email, Phone: req.Phone, Title: req.Title, AvatarURL: req.AvatarURL}, fields); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"id": c.Param("id")})
}

func (h *Handler) transferUser(c *gin.Context) {
	var req struct {
		OrgID string `json:"primary_org_id" binding:"required"`
	}
	if _, err := bindPersonnelInput(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	if err := h.personnel.Transfer(ctx, principal.MustFromContext(ctx), c.Param("id"), req.OrgID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"id": c.Param("id")})
}

func (h *Handler) batchUserStatus(c *gin.Context) {
	var req struct {
		IDs    []string      `json:"ids" binding:"required"`
		Status domain.Status `json:"status" binding:"required"`
	}
	if _, err := bindPersonnelInput(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := h.personnel.BatchStatus(ctx, principal.MustFromContext(ctx), req.IDs, req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) resetPassword(c *gin.Context) {
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	if _, err := bindPersonnelInput(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	if err := h.personnel.ResetPassword(ctx, principal.MustFromContext(ctx), c.Param("id"), req.Password); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"reset": true})
}

func (h *Handler) SetSessionRevoker(fn func(context.Context, string, string) error) {
	h.personnel.SetSessionRevoker(fn)
}
