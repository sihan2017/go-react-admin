package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type orgPO struct {
	ID           string    `gorm:"column:id;primaryKey"`
	TenantID     string    `gorm:"column:tenant_id"`
	ParentID     *string   `gorm:"column:parent_id"`
	Code         string    `gorm:"column:code"`
	Name         string    `gorm:"column:name"`
	OrgType      string    `gorm:"column:org_type"`
	Description  string    `gorm:"column:description"`
	Path         string    `gorm:"column:path"`
	Depth        int       `gorm:"column:depth"`
	SortOrder    int       `gorm:"column:sort_order"`
	Status       string    `gorm:"column:status"`
	LeaderID     *string   `gorm:"column:leader_id"`
	Source       string    `gorm:"column:source"`
	SyncConfigID string    `gorm:"column:sync_config_id"`
	ExternalID   string    `gorm:"column:external_id"`
	Ext          []byte    `gorm:"column:ext;type:jsonb"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

func (orgPO) TableName() string { return "sys_organizations" }

func toOrgDomain(po orgPO) *domain.Organization {
	ext := make(map[string]any)
	if len(po.Ext) > 0 {
		_ = json.Unmarshal(po.Ext, &ext)
	}
	orgType := po.OrgType
	if orgType == "" {
		orgType = "department"
	}
	return &domain.Organization{
		SyncConfigID: po.SyncConfigID,
		ID:           po.ID,
		TenantID:     po.TenantID,
		ParentID:     po.ParentID,
		Code:         po.Code,
		Name:         po.Name,
		OrgType:      orgType,
		Description:  po.Description,
		Path:         po.Path,
		Depth:        po.Depth,
		SortOrder:    po.SortOrder,
		Status:       domain.Status(po.Status),
		LeaderID:     po.LeaderID,
		Source:       domain.Source(po.Source),
		ExternalID:   po.ExternalID,
		Ext:          ext,
		CreatedAt:    po.CreatedAt,
		UpdatedAt:    po.UpdatedAt,
	}
}

func toOrgPO(o *domain.Organization) orgPO {
	extBytes, _ := json.Marshal(o.Ext)
	if len(extBytes) == 0 || string(extBytes) == "null" {
		extBytes = []byte("{}")
	}
	orgType := o.OrgType
	if orgType == "" {
		orgType = "department"
	}
	return orgPO{
		SyncConfigID: o.SyncConfigID,
		ID:           o.ID,
		TenantID:     o.TenantID,
		ParentID:     o.ParentID,
		Code:         o.Code,
		Name:         o.Name,
		OrgType:      orgType,
		Description:  o.Description,
		Path:         o.Path,
		Depth:        o.Depth,
		SortOrder:    o.SortOrder,
		Status:       string(o.Status),
		LeaderID:     o.LeaderID,
		Source:       string(o.Source),
		ExternalID:   o.ExternalID,
		Ext:          extBytes,
		CreatedAt:    o.CreatedAt,
		UpdatedAt:    o.UpdatedAt,
	}
}

type GormOrgRepo struct{ db *gorm.DB }

func NewGormOrgRepo(db *gorm.DB) *GormOrgRepo { return &GormOrgRepo{db: db} }

func (r *GormOrgRepo) Create(ctx context.Context, org *domain.Organization) error {
	po := toOrgPO(org)
	return uow.DBFromContext(ctx, r.db).Create(&po).Error
}

func (r *GormOrgRepo) Update(ctx context.Context, org *domain.Organization) error {
	po := toOrgPO(org)
	return uow.DBFromContext(ctx, r.db).Save(&po).Error
}

func (r *GormOrgRepo) UpdatePathPrefix(ctx context.Context, tenantID, oldPrefix, newPrefix string, depthDelta int) error {
	return uow.DBFromContext(ctx, r.db).Exec(`
		UPDATE sys_organizations
		SET path = ? || substring(path FROM ?),
		    depth = depth + ?,
		    updated_at = NOW()
		WHERE tenant_id = ? AND path LIKE ?
	`, newPrefix, len(oldPrefix)+1, depthDelta, tenantID, oldPrefix+"%").Error
}

func (r *GormOrgRepo) FindByID(ctx context.Context, tenantID, id string) (*domain.Organization, error) {
	var po orgPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toOrgDomain(po), nil
}

func (r *GormOrgRepo) FindByCode(ctx context.Context, tenantID, code string) (*domain.Organization, error) {
	var po orgPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND code = ?", tenantID, code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toOrgDomain(po), nil
}

func (r *GormOrgRepo) FindByExternalID(ctx context.Context, tenantID, extID string) (*domain.Organization, error) {
	var po orgPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND external_id = ?", tenantID, extID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toOrgDomain(po), nil
}

func (r *GormOrgRepo) ListAll(ctx context.Context, tenantID string) ([]domain.Organization, error) {
	var rows []orgPO
	if err := uow.DBFromContext(ctx, r.db).
		Where("tenant_id = ?", tenantID).
		Order("depth ASC, sort_order ASC, code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Organization, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toOrgDomain(row))
	}
	return out, nil
}

func (r *GormOrgRepo) ListSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error) {
	org, err := r.FindByID(ctx, tenantID, orgID)
	if err != nil || org == nil {
		return nil, err
	}
	var ids []string
	err = uow.DBFromContext(ctx, r.db).Model(&orgPO{}).
		Where("tenant_id = ? AND path LIKE ?", tenantID, org.Path+"%").
		Pluck("id", &ids).Error
	return ids, err
}

// ListActiveSubtreeIDs stops at inactive branches when expanding data scopes.
func (r *GormOrgRepo) ListActiveSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error) {
	root, err := r.FindByID(ctx, tenantID, orgID)
	if err != nil || root == nil || root.Status != domain.StatusActive {
		return nil, err
	}
	var ids []string
	err = uow.DBFromContext(ctx, r.db).Table("sys_organizations AS target").
		Where("target.tenant_id = ? AND target.path LIKE ? AND target.status = 'active'", tenantID, root.Path+"%").
		Where(`NOT EXISTS (SELECT 1 FROM sys_organizations AS ancestor
                    WHERE ancestor.tenant_id = target.tenant_id AND ancestor.path LIKE ?
                      AND ancestor.status <> 'active' AND target.path LIKE ancestor.path || '%')`, root.Path+"%").
		Order("target.id").Pluck("target.id", &ids).Error
	return ids, err
}

func (r *GormOrgRepo) Delete(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&orgPO{}).Error
}

// Position Repository
type posPO struct {
	ID          string    `gorm:"column:id;primaryKey"`
	TenantID    string    `gorm:"column:tenant_id"`
	Code        string    `gorm:"column:code"`
	Name        string    `gorm:"column:name"`
	Description string    `gorm:"column:description"`
	Status      string    `gorm:"column:status"`
	Source      string    `gorm:"column:source"`
	ExternalID  string    `gorm:"column:external_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (posPO) TableName() string { return "sys_positions" }

func toPosDomain(po posPO) *domain.Position {
	return &domain.Position{
		ID:          po.ID,
		TenantID:    po.TenantID,
		Code:        po.Code,
		Name:        po.Name,
		Description: po.Description,
		Status:      domain.Status(po.Status),
		Source:      domain.Source(po.Source),
		ExternalID:  po.ExternalID,
		CreatedAt:   po.CreatedAt,
		UpdatedAt:   po.UpdatedAt,
	}
}

type GormPositionRepo struct{ db *gorm.DB }

func NewGormPositionRepo(db *gorm.DB) *GormPositionRepo { return &GormPositionRepo{db: db} }

func (r *GormPositionRepo) Create(ctx context.Context, p *domain.Position) error {
	return uow.DBFromContext(ctx, r.db).Create(&posPO{
		ID: p.ID, TenantID: p.TenantID, Code: p.Code, Name: p.Name, Description: p.Description,
		Status: string(p.Status), Source: string(p.Source), ExternalID: p.ExternalID,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}).Error
}

func (r *GormPositionRepo) Update(ctx context.Context, p *domain.Position) error {
	return uow.DBFromContext(ctx, r.db).Save(&posPO{
		ID: p.ID, TenantID: p.TenantID, Code: p.Code, Name: p.Name, Description: p.Description,
		Status: string(p.Status), Source: string(p.Source), ExternalID: p.ExternalID,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}).Error
}

func (r *GormPositionRepo) FindByID(ctx context.Context, tenantID, id string) (*domain.Position, error) {
	var po posPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toPosDomain(po), nil
}

func (r *GormPositionRepo) FindByCode(ctx context.Context, tenantID, code string) (*domain.Position, error) {
	var po posPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND code = ?", tenantID, code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toPosDomain(po), nil
}

func (r *GormPositionRepo) FindByExternalID(ctx context.Context, tenantID, extID string) (*domain.Position, error) {
	var po posPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND external_id = ?", tenantID, extID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toPosDomain(po), nil
}

func (r *GormPositionRepo) ListAll(ctx context.Context, tenantID string) ([]domain.Position, error) {
	var rows []posPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("code ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Position, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toPosDomain(row))
	}
	return out, nil
}

func (r *GormPositionRepo) Delete(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&posPO{}).Error
}

// User & Membership Repositories
type userPO struct {
	ID           string     `gorm:"column:id;primaryKey"`
	TenantID     string     `gorm:"column:tenant_id"`
	Code         string     `gorm:"column:code"`
	Username     string     `gorm:"column:username"`
	DisplayName  string     `gorm:"column:display_name"`
	Gender       string     `gorm:"column:gender"`
	Email        string     `gorm:"column:email"`
	Phone        string     `gorm:"column:phone"`
	Title        string     `gorm:"column:title"`
	AvatarURL    string     `gorm:"column:avatar_url"`
	PasswordHash string     `gorm:"column:password_hash"`
	Status       string     `gorm:"column:status"`
	PrimaryOrgID *string    `gorm:"column:primary_org_id"`
	Source       string     `gorm:"column:source"`
	SyncConfigID string     `gorm:"column:sync_config_id"`
	ExternalID   string     `gorm:"column:external_id"`
	Ext          []byte     `gorm:"column:ext;type:jsonb"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

func (userPO) TableName() string { return "sys_users" }

type membershipPO struct {
	ID         string    `gorm:"column:id;primaryKey"`
	TenantID   string    `gorm:"column:tenant_id"`
	UserID     string    `gorm:"column:user_id"`
	OrgID      string    `gorm:"column:org_id"`
	PositionID *string   `gorm:"column:position_id"`
	IsPrimary  bool      `gorm:"column:is_primary"`
	IsLeader   bool      `gorm:"column:is_leader"`
	Source     string    `gorm:"column:source"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (membershipPO) TableName() string { return "sys_user_memberships" }

func toUserDomain(po userPO) *domain.User {
	ext := make(map[string]any)
	if len(po.Ext) > 0 {
		_ = json.Unmarshal(po.Ext, &ext)
	}
	g := domain.Gender(po.Gender)
	if g == "" {
		g = domain.GenderUnknown
	}
	return &domain.User{
		SyncConfigID: po.SyncConfigID,
		ID:           po.ID,
		TenantID:     po.TenantID,
		Code:         po.Code,
		Username:     po.Username,
		DisplayName:  po.DisplayName,
		Gender:       g,
		Email:        po.Email,
		Phone:        po.Phone,
		Title:        po.Title,
		AvatarURL:    po.AvatarURL,
		PasswordHash: po.PasswordHash,
		Status:       domain.Status(po.Status),
		PrimaryOrgID: po.PrimaryOrgID,
		Source:       domain.Source(po.Source),
		ExternalID:   po.ExternalID,
		Ext:          ext,
		LastLoginAt:  po.LastLoginAt,
		CreatedAt:    po.CreatedAt,
		UpdatedAt:    po.UpdatedAt,
	}
}

func toUserPO(u *domain.User) userPO {
	extBytes, _ := json.Marshal(u.Ext)
	if len(extBytes) == 0 || string(extBytes) == "null" {
		extBytes = []byte("{}")
	}
	g := string(u.Gender)
	if g == "" {
		g = string(domain.GenderUnknown)
	}
	return userPO{
		SyncConfigID: u.SyncConfigID,
		ID:           u.ID, TenantID: u.TenantID, Code: u.Code, Username: u.Username, DisplayName: u.DisplayName,
		Gender: g, Email: u.Email, Phone: u.Phone, Title: u.Title, AvatarURL: u.AvatarURL,
		PasswordHash: u.PasswordHash, Status: string(u.Status), PrimaryOrgID: u.PrimaryOrgID,
		Source: string(u.Source), ExternalID: u.ExternalID, Ext: extBytes,
		LastLoginAt: u.LastLoginAt, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

type GormUserRepo struct{ db *gorm.DB }

func NewGormUserRepo(db *gorm.DB) *GormUserRepo { return &GormUserRepo{db: db} }

func (r *GormUserRepo) Create(ctx context.Context, user *domain.User) error {
	po := toUserPO(user)
	return uow.DBFromContext(ctx, r.db).Create(&po).Error
}

func (r *GormUserRepo) Update(ctx context.Context, user *domain.User) error {
	po := toUserPO(user)
	return uow.DBFromContext(ctx, r.db).Save(&po).Error
}

func (r *GormUserRepo) UpdateStatusBatch(ctx context.Context, tenantID string, ids []string, status domain.Status) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := uow.DBFromContext(ctx, r.db).Model(&userPO{}).
		Where("tenant_id = ? AND id IN ?", tenantID, ids).
		Updates(map[string]any{"status": string(status), "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func (r *GormUserRepo) FindByID(ctx context.Context, tenantID, id string) (*domain.User, error) {
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindForUpdate(ctx context.Context, tenantID, id string) (*domain.User, error) {
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id = ? AND id = ?", tenantID, id).Take(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindByCode(ctx context.Context, tenantID, code string) (*domain.User, error) {
	if code == "" {
		return nil, nil
	}
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND code = ?", tenantID, code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindByUsername(ctx context.Context, tenantID, username string) (*domain.User, error) {
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND username = ?", tenantID, username).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindByEmail(ctx context.Context, tenantID, email string) (*domain.User, error) {
	if email == "" {
		return nil, nil
	}
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND email = ?", tenantID, email).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindByExternalID(ctx context.Context, tenantID, extID string) (*domain.User, error) {
	if extID == "" {
		return nil, nil
	}
	var po userPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND external_id = ?", tenantID, extID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toUserDomain(po), nil
}

func (r *GormUserRepo) FindUsersBasicByIDs(ctx context.Context, tenantID string, ids []string) (map[string]domain.UserBasic, error) {
	out := make(map[string]domain.UserBasic)
	if len(ids) == 0 {
		return out, nil
	}
	var rows []userPO
	if err := uow.DBFromContext(ctx, r.db).
		Select("id, code, username, display_name, avatar_url, primary_org_id").
		Where("tenant_id = ? AND id IN ?", tenantID, ids).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = domain.UserBasic{
			ID:           row.ID,
			Code:         row.Code,
			Username:     row.Username,
			DisplayName:  row.DisplayName,
			AvatarURL:    row.AvatarURL,
			PrimaryOrgID: row.PrimaryOrgID,
		}
	}
	return out, nil
}

func (r *GormUserRepo) CountUsersByPrimaryOrg(ctx context.Context, filter domain.UserFilter) (map[string]int, error) {
	type row struct {
		OrgID string `gorm:"column:primary_org_id"`
		Cnt   int    `gorm:"column:cnt"`
	}
	var rows []row
	err := r.scopedUsers(ctx, filter).
		Select("primary_org_id, COUNT(*) AS cnt").
		Where("primary_org_id IS NOT NULL").
		Group("primary_org_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.OrgID] = r.Cnt
	}
	return out, nil
}

func (r *GormUserRepo) scopedUsers(ctx context.Context, f domain.UserFilter) *gorm.DB {
	db := uow.DBFromContext(ctx, r.db)
	q := db.Model(&userPO{}).Where("tenant_id = ?", f.TenantID)
	if f.Access != nil {
		var expressions []clause.Expression
		for _, access := range f.Access {
			conditions := make([]clause.Expression, 0, 2)
			if access.UserIDs != nil {
				conditions = append(conditions, clause.Expr{SQL: "id IN ?", Vars: []any{access.UserIDs}})
			}
			if access.OrgIDs != nil {
				conditions = append(conditions, clause.Expr{SQL: "primary_org_id IN ?", Vars: []any{access.OrgIDs}})
			}
			if len(conditions) == 0 {
				expressions = []clause.Expression{clause.Expr{SQL: "TRUE"}}
				break
			}
			expressions = append(expressions, clause.And(conditions...))
		}
		if len(expressions) == 0 {
			q = q.Where("FALSE")
		} else {
			q = q.Where(clause.Or(expressions...))
		}
	}
	if f.RequestedOrgIDs != nil {
		q = q.Where("primary_org_id IN ?", f.RequestedOrgIDs)
	}
	return q
}

func (r *GormUserRepo) PersonnelStats(ctx context.Context, f domain.UserFilter) (domain.PersonnelStats, error) {
	out := domain.PersonnelStats{ByGender: []domain.PersonnelBucket{}, BySource: []domain.PersonnelBucket{}, ByStatus: []domain.PersonnelBucket{}, ByOrganization: []domain.PersonnelBucket{}}
	var counts struct{ Total, Active int64 }
	if err := r.scopedUsers(ctx, f).Select("COUNT(*) AS total, COUNT(*) FILTER (WHERE status = 'active') AS active").Scan(&counts).Error; err != nil {
		return out, err
	}
	out.Total, out.Active = counts.Total, counts.Active
	if err := r.scopedUsers(ctx, f).Select("gender AS key, COUNT(*) AS count").Group("gender").Order("count DESC, key ASC").Scan(&out.ByGender).Error; err != nil {
		return out, err
	}
	if err := r.scopedUsers(ctx, f).Select("source AS key, COUNT(*) AS count").Group("source").Order("count DESC, key ASC").Scan(&out.BySource).Error; err != nil {
		return out, err
	}
	if err := r.scopedUsers(ctx, f).Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC, key ASC").Scan(&out.ByStatus).Error; err != nil {
		return out, err
	}
	groups := r.scopedUsers(ctx, f).Select("primary_org_id, COUNT(*) AS count").Group("primary_org_id")
	if err := uow.DBFromContext(ctx, r.db).Table("(?) AS stats", groups).
		Joins("LEFT JOIN sys_organizations AS o ON o.id = stats.primary_org_id AND o.tenant_id = ?", f.TenantID).
		Select("COALESCE(o.name || '(' || o.code || ')', '') AS key, stats.count").
		Order("stats.count DESC, key ASC").Limit(5).Scan(&out.ByOrganization).Error; err != nil {
		return out, err
	}
	return out, nil
}

func (r *GormUserRepo) List(ctx context.Context, f domain.UserFilter) ([]domain.User, int64, error) {
	q := r.scopedUsers(ctx, f)
	if f.OwnerID != "" {
		q = q.Where("id = ?", f.OwnerID)
	}
	if len(f.OrgIDs) > 0 {
		q = q.Where("primary_org_id IN ? OR id IN (SELECT user_id FROM sys_user_memberships WHERE tenant_id = ? AND org_id IN ?)",
			f.OrgIDs, f.TenantID, f.OrgIDs)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(code ILIKE ? OR username ILIKE ? OR display_name ILIKE ?)", like, like, like)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Source != "" {
		q = q.Where("source = ?", f.Source)
	}
	if f.Gender != "" {
		q = q.Where("gender = ?", f.Gender)
	}
	if f.RoleCode != "" {
		q = q.Where(`id IN (
			SELECT rb.subject_id FROM authz_role_bindings rb
			JOIN authz_roles rl ON rl.id = rb.role_id
			WHERE rb.tenant_id = ? AND rb.subject_kind = 'user' AND rl.code = ?
              AND rl.tenant_id = rb.tenant_id AND rl.status = 'active' AND (rb.expires_at IS NULL OR rb.expires_at > NOW())
		)`, f.TenantID, f.RoleCode)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []userPO
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if err := q.Order("code ASC, created_at DESC").Offset(f.Offset).Limit(f.Limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]domain.User, 0, len(rows))
	for _, r := range rows {
		out = append(out, *toUserDomain(r))
	}
	return out, total, nil
}

func (r *GormUserRepo) ListBySource(ctx context.Context, tenantID string, source domain.Source) ([]domain.User, error) {
	var rows []userPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND source = ?", tenantID, string(source)).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.User, 0, len(rows))
	for _, r := range rows {
		out = append(out, *toUserDomain(r))
	}
	return out, nil
}

func (r *GormUserRepo) ListMemberships(ctx context.Context, tenantID, userID string) ([]domain.Membership, error) {
	var rows []membershipPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND user_id = ?", tenantID, userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Membership, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Membership{
			ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, OrgID: row.OrgID,
			PositionID: row.PositionID, IsPrimary: row.IsPrimary, IsLeader: row.IsLeader,
			Source: domain.Source(row.Source), CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

func (r *GormUserRepo) ReplaceMemberships(ctx context.Context, tenantID, userID string, items []domain.Membership) error {
	db := uow.DBFromContext(ctx, r.db)
	if err := db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).Delete(&membershipPO{}).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	pos := make([]membershipPO, 0, len(items))
	for _, it := range items {
		pos = append(pos, membershipPO{
			ID: it.ID, TenantID: tenantID, UserID: userID, OrgID: it.OrgID,
			PositionID: it.PositionID, IsPrimary: it.IsPrimary, IsLeader: it.IsLeader,
			Source: string(it.Source), CreatedAt: it.CreatedAt,
		})
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pos).Error
}

// ListAll loads every user of a tenant (used by directory sync to resolve
// creates vs updates in memory instead of one query per record).
func (r *GormUserRepo) ListAll(ctx context.Context, tenantID string) ([]domain.User, error) {
	var rows []userPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toUserDomain(row))
	}
	return out, nil
}

// BulkCreate inserts users in batches of 1000 (single multi-row statements).
func (r *GormUserRepo) BulkCreate(ctx context.Context, users []*domain.User) error {
	if len(users) == 0 {
		return nil
	}
	pos := make([]userPO, 0, len(users))
	for _, u := range users {
		pos = append(pos, toUserPO(u))
	}
	return uow.DBFromContext(ctx, r.db).CreateInBatches(pos, 1000).Error
}

// BulkCreateMemberships inserts memberships in batches, ignoring duplicates.
func (r *GormUserRepo) BulkCreateMemberships(ctx context.Context, items []domain.Membership) error {
	if len(items) == 0 {
		return nil
	}
	pos := make([]membershipPO, 0, len(items))
	for _, it := range items {
		pos = append(pos, membershipPO{
			ID: it.ID, TenantID: it.TenantID, UserID: it.UserID, OrgID: it.OrgID,
			PositionID: it.PositionID, IsPrimary: it.IsPrimary, IsLeader: it.IsLeader,
			Source: string(it.Source), CreatedAt: it.CreatedAt,
		})
	}
	return uow.DBFromContext(ctx, r.db).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(pos, 2000).Error
}

// DeleteMembershipsByUserIDs removes all memberships of the given users
// (chunked IN clauses) — the bulk counterpart of ReplaceMemberships.
func (r *GormUserRepo) DeleteMembershipsByUserIDs(ctx context.Context, tenantID string, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	db := uow.DBFromContext(ctx, r.db)
	for i := 0; i < len(userIDs); i += 1000 {
		end := i + 1000
		if end > len(userIDs) {
			end = len(userIDs)
		}
		if err := db.Where("tenant_id = ? AND user_id IN ?", tenantID, userIDs[i:end]).Delete(&membershipPO{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *GormUserRepo) IsOrgLeader(ctx context.Context, tenantID, userID, orgID string) (bool, error) {
	var cnt int64
	if err := uow.DBFromContext(ctx, r.db).Model(&orgPO{}).
		Where("tenant_id = ? AND id = ? AND leader_id = ?", tenantID, orgID, userID).Count(&cnt).Error; err != nil {
		return false, err
	}
	if cnt > 0 {
		return true, nil
	}
	err := uow.DBFromContext(ctx, r.db).Model(&membershipPO{}).
		Where("tenant_id = ? AND user_id = ? AND org_id = ? AND is_leader = true", tenantID, userID, orgID).Count(&cnt).Error
	return cnt > 0, err
}
