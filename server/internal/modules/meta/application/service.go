package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

type MetaService struct {
	repo   domain.DynamicRepository
	authz  *authzapp.AuthzService
	lookup domain.SubjectLookup
	bus    events.Bus

	mu      sync.RWMutex
	hooks   map[string][]domain.ModelHook
	modelMu sync.Mutex // Serializes definition edits with catalog updates.
}

func NewMetaService(
	repo domain.DynamicRepository,
	authz *authzapp.AuthzService,
	bus events.Bus,
) *MetaService {
	return &MetaService{
		repo:  repo,
		authz: authz,
		bus:   bus,
		hooks: make(map[string][]domain.ModelHook),
	}
}

func (s *MetaService) SetLookup(l domain.SubjectLookup) {
	s.lookup = l
}

func (s *MetaService) RegisterHook(h domain.ModelHook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := h.ModelName()
	if name == "" {
		name = "*"
	}
	s.hooks[name] = append(s.hooks[name], h)
}

func (s *MetaService) matchingHooks(modelName string) []domain.ModelHook {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.ModelHook
	out = append(out, s.hooks["*"]...)
	out = append(out, s.hooks[modelName]...)
	return out
}

// Bootstrap ensures dynamic model tables, registers permissions for published models,
// and seeds sample enterprise models on first startup.
func (s *MetaService) Bootstrap(ctx context.Context, tenantID string) error {
	if tenantID == "" {
		tenantID = "default"
	}
	models, err := s.repo.ListModelDefs(ctx, tenantID)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		if err := s.seedEnterpriseModels(ctx, tenantID); err != nil {
			return err
		}
		models, err = s.repo.ListModelDefs(ctx, tenantID)
		if err != nil {
			return err
		}
	}

	hasPublishedModels := false
	for _, m := range models {
		if m.StorageStrategy == domain.StorageTable {
			if err := s.repo.EnsurePhysicalTable(ctx, m); err != nil {
				return err
			}
		}
		if m.Status == "published" {
			RegisterDynamicModelAuthz(s.authz.Registry(), m)
			hasPublishedModels = true
		}
	}
	if hasPublishedModels {
		if err := s.authz.SyncDynamicPermissions(ctx, tenantID); err != nil {
			return err
		}
	}
	return nil
}

func (s *MetaService) ListModels(ctx context.Context, tenantID string) ([]domain.ModelDef, error) {
	models, err := s.repo.ListModelDefs(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.CountRecordsByModel(ctx, tenantID, models)
	if err == nil {
		for i := range models {
			models[i].RecordCount = counts[models[i].Name]
		}
	}
	return models, nil
}

func (s *MetaService) GetModel(ctx context.Context, tenantID, name string) (*domain.ModelDef, error) {
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apperr.NotFound("dynamic model not found")
	}
	if counts, err := s.repo.CountRecordsByModel(ctx, tenantID, []domain.ModelDef{*m}); err == nil {
		m.RecordCount = counts[m.Name]
	}
	return m, nil
}

func (s *MetaService) CreateModel(ctx context.Context, tenantID string, in domain.ModelDef) (*domain.ModelDef, error) {
	in.TenantID = tenantID
	in.ID = uuid.NewString()
	in.Version = 1
	in.CreatedAt = time.Now().UTC()
	in.Status = "draft"
	in.TableName = ""
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.CreateModelDef(ctx, &in); err != nil {
		return nil, err
	}
	return s.GetModel(ctx, tenantID, in.Name)
}

func (s *MetaService) UpdateModel(ctx context.Context, tenantID, name string, in domain.ModelDef) (*domain.ModelDef, error) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	current, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, apperr.NotFound("dynamic model not found")
	}
	in.Name, in.ID, in.TenantID = current.Name, current.ID, current.TenantID
	in.Version, in.CreatedAt, in.Status = current.Version+1, current.CreatedAt, current.Status
	in.StorageStrategy, in.TableName = current.StorageStrategy, current.TableName
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateModelDef(ctx, &in, current.Version); err != nil {
		return nil, err
	}
	if in.Status == "published" {
		RegisterDynamicModelAuthz(s.authz.Registry(), in)
		if err := s.authz.SyncDynamicPermissions(ctx, tenantID); err != nil {
			return nil, err
		}
	}
	return s.GetModel(ctx, tenantID, in.Name)
}

func (s *MetaService) PublishModel(ctx context.Context, tenantID, name string) (*domain.ModelDef, error) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apperr.NotFound("dynamic model not found")
	}
	m.Status = "published"
	m.Version++
	if err := s.repo.UpdateModelDef(ctx, m, m.Version-1); err != nil {
		return nil, err
	}
	RegisterDynamicModelAuthz(s.authz.Registry(), *m)
	if err := s.authz.SyncDynamicPermissions(ctx, tenantID); err != nil {
		return nil, err
	}
	return s.GetModel(ctx, tenantID, name)
}

func (s *MetaService) MaterializeModel(ctx context.Context, tenantID, name string) (*domain.ModelDef, int64, error) {
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return nil, 0, err
	}
	if m == nil {
		return nil, 0, apperr.NotFound("dynamic model not found")
	}
	if m.StorageStrategy == domain.StorageTable {
		if err := s.repo.EnsurePhysicalTable(ctx, *m); err != nil {
			return nil, 0, err
		}
		out, _ := s.GetModel(ctx, tenantID, name)
		return out, 0, nil
	}
	migrated, err := s.repo.MaterializeToTable(ctx, m)
	if err != nil {
		return nil, 0, err
	}
	if s.bus != nil {
		s.emit(ctx, "meta.model.materialized", tenantID, map[string]any{
			"model":    m.Name,
			"table":    m.TableName,
			"migrated": migrated,
		})
	}
	out, err := s.GetModel(ctx, tenantID, name)
	return out, migrated, err
}

func (s *MetaService) PreviewDDL(ctx context.Context, tenantID, name string) (string, error) {
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", apperr.NotFound("dynamic model not found")
	}
	return s.repo.PreviewDDL(*m)
}

func (s *MetaService) DeleteModel(ctx context.Context, tenantID, name string) error {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return err
	}
	if m == nil {
		return apperr.NotFound("dynamic model not found")
	}
	counts, _ := s.repo.CountRecordsByModel(ctx, tenantID, []domain.ModelDef{*m})
	if counts[name] > 0 {
		return apperr.Conflict("cannot delete model that still has records")
	}
	if err := s.repo.DeleteModelDef(ctx, tenantID, name); err != nil {
		return err
	}
	if m.Status == "published" {
		s.authz.Registry().UnregisterDynamicResource(modelResource(*m))
		return s.authz.SyncDynamicPermissions(ctx, tenantID)
	}
	return nil
}

func (s *MetaService) requirePublishedModel(ctx context.Context, tenantID, name string) (*domain.ModelDef, error) {
	m, err := s.repo.GetModelDef(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apperr.NotFound("dynamic model not found")
	}
	if m.Status != "published" {
		return nil, apperr.Forbidden("model is still in draft status; publish it before accessing data endpoints")
	}
	return m, nil
}

func (s *MetaService) QueryRecords(ctx context.Context, p principal.Principal, modelName string, q domain.RecordQuery) ([]domain.Record, int64, *domain.ModelDef, error) {
	tid := p.EffectiveTenant()
	m, plan, err := s.authorizeLedger(ctx, p, modelName, listRecords)
	if err != nil {
		return nil, 0, nil, err
	}
	q.TenantID = tid
	q.Access = make([]domain.RecordAccessClause, 0, len(plan.Branches))
	for _, branch := range plan.Branches {
		q.Access = append(q.Access, domain.RecordAccessClause{
			IDs: branch.Clause.UserIDs, OrgIDs: branch.Clause.OrgIDs, OwnerIDs: branch.Clause.OwnerIDs,
		})
	}

	items, total, err := s.repo.QueryRecords(ctx, *m, q)
	if err != nil {
		return nil, 0, nil, err
	}
	s.enrichRecordNames(ctx, tid, items)
	return items, total, m, nil
}

func (s *MetaService) GetRecord(ctx context.Context, p principal.Principal, modelName, id string) (*domain.Record, *domain.ModelDef, error) {
	tid := p.EffectiveTenant()
	m, plan, err := s.authorizeLedger(ctx, p, modelName, recordDetail)
	if err != nil {
		return nil, nil, err
	}
	rec, err := s.repo.GetRecord(ctx, *m, tid, id)
	if err != nil {
		return nil, nil, err
	}
	if rec == nil || !plan.Allows(ledgerRow(rec)) {
		return nil, nil, apperr.NotFound("record not found")
	}
	slice := []domain.Record{*rec}
	s.enrichRecordNames(ctx, tid, slice)
	return &slice[0], m, nil
}

func (s *MetaService) CreateRecord(ctx context.Context, p principal.Principal, modelName string, orgID *string, data map[string]any) (*domain.Record, error) {
	tid := p.EffectiveTenant()
	m, plan, err := s.authorizeLedger(ctx, p, modelName, createRecord)
	if err != nil {
		return nil, err
	}
	if (orgID == nil || *orgID == "") && p.PrimaryOrg != "" {
		orgID = &p.PrimaryOrg
	}

	hooks := s.matchingHooks(m.Name)
	var rec *domain.Record
	// Retry on uniqueness conflicts: default expressions such as seq() are
	// re-evaluated on every attempt, so a regenerated code resolves collisions
	// caused by the in-memory counter resetting after a restart.
	const maxCreateAttempts = 3
	for attempt := 1; attempt <= maxCreateAttempts; attempt++ {
		clean, err := domain.PrepareAndValidateRecord(*m, data, nil, p, true)
		if err != nil {
			return nil, err
		}
		rec = &domain.Record{
			ID:        uuid.NewString(),
			TenantID:  tid,
			ModelName: m.Name,
			OrgID:     orgID,
			OwnerID:   p.ID,
			Data:      clean,
			Version:   1,
		}
		if !plan.Allows(ledgerRow(rec)) {
			return nil, apperr.Forbidden("record is outside the permitted scope")
		}
		for _, hk := range hooks {
			if err := hk.BeforeSave(ctx, rec); err != nil {
				return nil, err
			}
		}
		if !plan.Allows(ledgerRow(rec)) {
			return nil, apperr.Forbidden("record is outside the permitted scope")
		}
		err = s.repo.CreateRecord(ctx, *m, rec)
		if err == nil {
			break
		}
		var ae *apperr.AppError
		if errors.As(err, &ae) && ae.Code == apperr.CodeConflict && attempt < maxCreateAttempts {
			continue
		}
		return nil, err
	}
	for _, hk := range hooks {
		_ = hk.AfterSave(ctx, rec)
	}
	s.emit(ctx, "meta.record.created", tid, map[string]any{"model": m.Name, "id": rec.ID})
	slice := []domain.Record{*rec}
	s.enrichRecordNames(ctx, tid, slice)
	return &slice[0], nil
}

func (s *MetaService) UpdateRecord(ctx context.Context, p principal.Principal, modelName, id string, orgID *string, data map[string]any) (*domain.Record, error) {
	tid := p.EffectiveTenant()
	m, plan, err := s.authorizeLedger(ctx, p, modelName, updateRecord)
	if err != nil {
		return nil, err
	}
	rec, err := s.repo.GetRecord(ctx, *m, tid, id)
	if err != nil {
		return nil, err
	}
	if rec == nil || !plan.Allows(ledgerRow(rec)) {
		return nil, apperr.NotFound("record not found")
	}
	source := ledgerRow(rec)

	clean, err := domain.PrepareAndValidateRecord(*m, data, rec.Data, p, false)
	if err != nil {
		return nil, err
	}
	if orgID != nil {
		if *orgID == "" {
			rec.OrgID = nil
		} else {
			rec.OrgID = orgID
		}
	}
	rec.Data = clean
	hooks := s.matchingHooks(m.Name)
	for _, hk := range hooks {
		if err := hk.BeforeSave(ctx, rec); err != nil {
			return nil, err
		}
	}
	if !plan.AllowsTogether(source, ledgerRow(rec)) {
		return nil, apperr.Forbidden("record is outside the permitted scope")
	}
	if err := s.repo.UpdateRecord(ctx, *m, rec); err != nil {
		return nil, err
	}
	for _, hk := range hooks {
		_ = hk.AfterSave(ctx, rec)
	}
	s.emit(ctx, "meta.record.updated", tid, map[string]any{"model": m.Name, "id": rec.ID})
	slice := []domain.Record{*rec}
	s.enrichRecordNames(ctx, tid, slice)
	return &slice[0], nil
}

func (s *MetaService) DeleteRecord(ctx context.Context, p principal.Principal, modelName, id string) error {
	tid := p.EffectiveTenant()
	m, plan, err := s.authorizeLedger(ctx, p, modelName, deleteRecord)
	if err != nil {
		return err
	}
	rec, err := s.repo.GetRecord(ctx, *m, tid, id)
	if err != nil {
		return err
	}
	if rec == nil || !plan.Allows(ledgerRow(rec)) {
		return apperr.NotFound("record not found")
	}
	if err := s.repo.DeleteRecord(ctx, *m, tid, id, rec.Version); err != nil {
		return err
	}
	s.emit(ctx, "meta.record.deleted", tid, map[string]any{"model": m.Name, "id": id})
	return nil
}

func (s *MetaService) emit(ctx context.Context, topic, tenantID string, payload any) {
	if s.bus == nil {
		return
	}
	if ev, err := events.New(topic, tenantID, payload); err == nil {
		_ = s.bus.Publish(ctx, ev)
	}
}

func (s *MetaService) enrichRecordNames(ctx context.Context, tenantID string, items []domain.Record) {
	if s.lookup == nil || len(items) == 0 {
		return
	}
	uSet := make(map[string]struct{})
	oSet := make(map[string]struct{})
	for _, it := range items {
		if it.OwnerID != "" {
			uSet[it.OwnerID] = struct{}{}
		}
		if it.OrgID != nil && *it.OrgID != "" {
			oSet[*it.OrgID] = struct{}{}
		}
	}
	var uids, oids []string
	for k := range uSet {
		uids = append(uids, k)
	}
	for k := range oSet {
		oids = append(oids, k)
	}
	uMap, _ := s.lookup.LookupUserNames(ctx, tenantID, uids)
	oMap, _ := s.lookup.LookupOrgNames(ctx, tenantID, oids)
	for i := range items {
		if name, ok := uMap[items[i].OwnerID]; ok {
			items[i].OwnerName = name
		}
		if items[i].OrgID != nil {
			if name, ok := oMap[*items[i].OrgID]; ok {
				items[i].OrgName = name
			}
		}
	}
}

func floatPtr(v float64) *float64 { return &v }

func (s *MetaService) seedEnterpriseModels(ctx context.Context, tenantID string) error {
	now := time.Now().UTC()
	models := []domain.ModelDef{
		{
			ID:              uuid.NewString(),
			TenantID:        tenantID,
			Name:            "customer",
			DisplayName:     "客户主数据",
			DisplayNameEn:   "Customer Master",
			Description:     "灵活 JSONB 存储的企业客户主数据：自动编号、分级授信校验与组织归属隔离",
			Icon:            "Building2",
			StorageStrategy: domain.StorageJSONB,
			Version:         1,
			Status:          "published",
			ExposeMenu:      true,
			CreatedAt:       now,
			UpdatedAt:       now,
			Fields: []domain.FieldDef{
				{Name: "code", Label: "客户编码", LabelEn: "Customer Code", Type: domain.FieldString, Required: true, Unique: true, Indexed: true, Searchable: true, ShowInList: true, DefaultExpr: `seq("CUST")`},
				{Name: "name", Label: "客户全称", LabelEn: "Customer Name", Type: domain.FieldString, Required: true, Indexed: true, Searchable: true, ShowInList: true},
				{Name: "tier", Label: "客户等级", LabelEn: "Tier", Type: domain.FieldEnum, Required: true, Indexed: true, ShowInList: true, EnumValues: []string{"strategic", "enterprise", "standard"}, DefaultExpr: `"standard"`},
				{Name: "industry", Label: "所属行业", LabelEn: "Industry", Type: domain.FieldEnum, Required: true, Searchable: true, ShowInList: true, EnumValues: []string{"finance", "manufacturing", "gov", "retail", "internet"}, DefaultExpr: `"enterprise"`},
				{Name: "credit_limit", Label: "授信额度(万)", LabelEn: "Credit Limit (10k)", Type: domain.FieldNumber, Required: true, ShowInList: true, Min: floatPtr(0), DefaultExpr: `50`},
				{Name: "contact_name", Label: "首要联系人", LabelEn: "Primary Contact", Type: domain.FieldString, Required: true, Searchable: true, ShowInList: true},
				{Name: "contact_phone", Label: "联系电话", LabelEn: "Phone", Type: domain.FieldString, Searchable: true, ShowInList: false},
				{Name: "signed_at", Label: "签约日期", LabelEn: "Signed Date", Type: domain.FieldDateTime, ShowInList: false, DefaultExpr: `today()`},
				{Name: "vip_support", Label: "专属FDE保障", LabelEn: "VIP SLA", Type: domain.FieldBoolean, ShowInList: true, DefaultExpr: `false`},
			},
			Validations: []domain.ValidationRule{
				{
					Name:       "strategic_credit_min",
					Expression: `tier != "strategic" || credit_limit >= 100`,
					Message:    "战略客户 (strategic) 授信额度必须 >= 100 万元",
				},
			},
		},
		{
			ID:              uuid.NewString(),
			TenantID:        tenantID,
			Name:            "project_delivery",
			DisplayName:     "FDE 交付项目台账",
			DisplayNameEn:   "FDE Delivery Projects",
			Description:     "已固化为 PostgreSQL 独立物理表 (dyn_t_project_delivery)，支撑高频筛选与看板分析",
			Icon:            "FolderKanban",
			StorageStrategy: domain.StorageTable,
			TableName:       "dyn_t_project_delivery",
			Version:         1,
			Status:          "published",
			ExposeMenu:      true,
			CreatedAt:       now,
			UpdatedAt:       now,
			Fields: []domain.FieldDef{
				{Name: "project_code", Label: "项目编号", LabelEn: "Project Code", Type: domain.FieldString, Required: true, Unique: true, Indexed: true, Searchable: true, ShowInList: true, DefaultExpr: `seq("PRJ")`},
				{Name: "project_name", Label: "项目名称", LabelEn: "Project Name", Type: domain.FieldString, Required: true, Searchable: true, ShowInList: true},
				{Name: "phase", Label: "当前阶段", LabelEn: "Phase", Type: domain.FieldEnum, Required: true, Indexed: true, ShowInList: true, EnumValues: []string{"discovery", "implementation", "uat", "golive", "completed"}, DefaultExpr: `"implementation"`},
				{Name: "budget_wan", Label: "合同金额(万)", LabelEn: "Budget (10k)", Type: domain.FieldNumber, Required: true, ShowInList: true, Min: floatPtr(0), DefaultExpr: `80`},
				{Name: "progress", Label: "交付进度(%)", LabelEn: "Progress (%)", Type: domain.FieldNumber, Required: true, ShowInList: true, Min: floatPtr(0), Max: floatPtr(100), DefaultExpr: `10`},
				{Name: "lead_user_id", Label: "交付负责人", LabelEn: "Delivery Lead", Type: domain.FieldRef, RefTarget: "org.user", ShowInList: false},
				{Name: "target_date", Label: "计划验收日期", LabelEn: "Target Go-Live", Type: domain.FieldDateTime, ShowInList: true, DefaultExpr: `today()`},
				{Name: "on_track", Label: "健康正常", LabelEn: "On Track", Type: domain.FieldBoolean, ShowInList: true, DefaultExpr: `true`},
			},
			Validations: []domain.ValidationRule{
				{
					Name:       "completed_must_be_100",
					Expression: `phase != "completed" || progress == 100`,
					Message:    "项目处于 completed 已结项阶段时，交付进度必须为 100%",
				},
			},
		},
		{
			ID:              uuid.NewString(),
			TenantID:        tenantID,
			Name:            "it_asset",
			DisplayName:     "IT 资产台账",
			DisplayNameEn:   "IT Asset Registry",
			Description:     "企业设备与云资源资产动态登记表，演示通用 JSONB + 组织隔离控制",
			Icon:            "Laptop",
			StorageStrategy: domain.StorageJSONB,
			Version:         1,
			Status:          "published",
			ExposeMenu:      true,
			CreatedAt:       now,
			UpdatedAt:       now,
			Fields: []domain.FieldDef{
				{Name: "asset_no", Label: "资产编号", LabelEn: "Asset No", Type: domain.FieldString, Required: true, Unique: true, Indexed: true, Searchable: true, ShowInList: true, DefaultExpr: `seq("AST")`},
				{Name: "device_name", Label: "资产名称", LabelEn: "Asset Name", Type: domain.FieldString, Required: true, Searchable: true, ShowInList: true},
				{Name: "category", Label: "资产类别", LabelEn: "Category", Type: domain.FieldEnum, Required: true, ShowInList: true, EnumValues: []string{"laptop", "server", "license", "network"}, DefaultExpr: `"laptop"`},
				{Name: "serial_no", Label: "序列号", LabelEn: "Serial No", Type: domain.FieldString, Searchable: true, ShowInList: true},
				{Name: "unit_price", Label: "采购单价(元)", LabelEn: "Unit Price", Type: domain.FieldNumber, ShowInList: true, Min: floatPtr(0), DefaultExpr: `9500`},
				{Name: "assignee_id", Label: "领用员工", LabelEn: "Assignee", Type: domain.FieldRef, RefTarget: "org.user", ShowInList: false},
				{Name: "in_warranty", Label: "在保状态", LabelEn: "In Warranty", Type: domain.FieldBoolean, ShowInList: true, DefaultExpr: `true`},
			},
		},
	}

	for i := range models {
		if err := s.repo.CreateModelDef(ctx, &models[i]); err != nil {
			return err
		}
	}

	// Seed rich sample data rows
	industries := []string{"finance", "manufacturing", "gov", "retail", "internet"}
	tiers := []string{"strategic", "enterprise", "standard"}
	customers := []string{
		"招商数字金融科技有限公司", "华润智能制造集团", "国家电网华东数字中心", "海尔工业互联网平台",
		"顺丰速运供应链科技", "中国银联云计算事业部", "比亚迪汽车工程研究院", "宁德时代数智化运营中心",
		"中信证券机构业务科技部", "宝武钢铁集团信息中心", "海康威视政企解决方案部", "迈瑞医疗全球供应链中心",
		"京东物流智能仓储事业部", "美的集团数字科技研究院", "中兴通讯企业数字化部", "太平洋保险数智运营平台",
	}
	for i, cname := range customers {
		tier := tiers[i%len(tiers)]
		credit := float64(60 + (i%5)*40)
		if tier == "strategic" {
			credit = float64(180 + i*25)
		}
		rec := &domain.Record{
			ID:        uuid.NewString(),
			TenantID:  tenantID,
			ModelName: "customer",
			OwnerID:   "seed",
			Data: map[string]any{
				"code":          fmt.Sprintf("CUST-2026-%03d", i+1),
				"name":          cname,
				"tier":          tier,
				"industry":      industries[i%len(industries)],
				"credit_limit":  credit,
				"contact_name":  []string{"张总监", "李经理", "王架构师", "陈主任"}[i%4],
				"contact_phone": fmt.Sprintf("139%08d", 10002000+i*137),
				"signed_at":     now.AddDate(0, -(i % 8), -(i % 20)).Format(time.RFC3339),
				"vip_support":   tier == "strategic",
			},
		}
		if err := s.repo.CreateRecord(ctx, models[0], rec); err != nil {
			return err
		}
	}

	phases := []string{"discovery", "implementation", "uat", "golive", "completed"}
	projects := []string{
		"集团统一身份底座与零信任网关交付", "制造事业群主数据组织同步平台改造",
		"金融风控 Copilot 智能授权体系建设", "华南供应链动态表单中心二期升级",
		"智慧园区设备资产全生命周期治理", "多云运维 API Key 与短效令牌管控中心",
		"数字政企统一门户 SSO 联邦对接", "核心ERP扩展模型热发布引擎试点",
		"跨省分支机构七层组织权限梳理", "高并发微服务审计与限流网关切换",
		"集团数据中台动态元数据建模底座", "研发效能度量与自动同步任务调度升级",
	}
	for i, pname := range projects {
		ph := phases[i%len(phases)]
		prog := float64(25 + (i%4)*20)
		if ph == "completed" {
			prog = 100
		} else if ph == "golive" {
			prog = 92
		}
		rec := &domain.Record{
			ID:        uuid.NewString(),
			TenantID:  tenantID,
			ModelName: "project_delivery",
			OwnerID:   "seed",
			Data: map[string]any{
				"project_code": fmt.Sprintf("PRJ-2026-%03d", i+1),
				"project_name": pname,
				"phase":        ph,
				"budget_wan":   float64(90 + (i%6)*45),
				"progress":     prog,
				"target_date":  now.AddDate(0, (i%5)+1, 10).Format(time.RFC3339),
				"on_track":     i%4 != 3,
			},
		}
		if err := s.repo.CreateRecord(ctx, models[1], rec); err != nil {
			return err
		}
	}

	categories := []string{"laptop", "server", "license", "network"}
	assets := []string{
		"MacBook Pro 16 M4 Max 研发工作站", "NVIDIA L40S 推理集群节点 #01",
		"JetBrains All Products 企业年订阅", "华为 CloudEngine 核心交换机",
		"ThinkPad X1 Carbon 交付专员笔记本", "PostgreSQL HA 生产主库服务器",
		"APISIX 企业网关高可用节点 #02", "Cisco Catalyst 接入交换机",
		"Mac Studio M3 Ultra 模型编译机", "Synology 企业级备份存储阵列",
	}
	for i, aname := range assets {
		rec := &domain.Record{
			ID:        uuid.NewString(),
			TenantID:  tenantID,
			ModelName: "it_asset",
			OwnerID:   "seed",
			Data: map[string]any{
				"asset_no":    fmt.Sprintf("AST-2026-%03d", i+1),
				"device_name": aname,
				"category":    categories[i%len(categories)],
				"serial_no":   fmt.Sprintf("SN-%X-%04d", 202600+i, 8100+i),
				"unit_price":  float64(6800 + (i%5)*4200),
				"in_warranty": i%5 != 4,
			},
		}
		if err := s.repo.CreateRecord(ctx, models[2], rec); err != nil {
			return err
		}
	}
	return nil
}
