package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/zhoujian/go-react-admin/server/internal/bootstrap"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"gorm.io/gorm/clause"
)

type scaleOrgRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	TenantID    string    `gorm:"column:tenant_id"`
	ParentID    *string   `gorm:"column:parent_id"`
	Code        string    `gorm:"column:code"`
	Name        string    `gorm:"column:name"`
	OrgType     string    `gorm:"column:org_type"`
	Description string    `gorm:"column:description"`
	Path        string    `gorm:"column:path"`
	Depth       int       `gorm:"column:depth"`
	SortOrder   int       `gorm:"column:sort_order"`
	Status      string    `gorm:"column:status"`
	LeaderID    *string   `gorm:"column:leader_id"`
	Source      string    `gorm:"column:source"`
	ExternalID  string    `gorm:"column:external_id"`
	Ext         []byte    `gorm:"column:ext;type:jsonb"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (scaleOrgRow) TableName() string { return "sys_organizations" }

type scalePosRow struct {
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

func (scalePosRow) TableName() string { return "sys_positions" }

type scaleUserRow struct {
	ID           string    `gorm:"column:id;primaryKey"`
	TenantID     string    `gorm:"column:tenant_id"`
	Code         string    `gorm:"column:code"`
	Username     string    `gorm:"column:username"`
	DisplayName  string    `gorm:"column:display_name"`
	Gender       string    `gorm:"column:gender"`
	Email        string    `gorm:"column:email"`
	Phone        string    `gorm:"column:phone"`
	Title        string    `gorm:"column:title"`
	AvatarURL    string    `gorm:"column:avatar_url"`
	PasswordHash string    `gorm:"column:password_hash"`
	Status       string    `gorm:"column:status"`
	PrimaryOrgID *string   `gorm:"column:primary_org_id"`
	Source       string    `gorm:"column:source"`
	ExternalID   string    `gorm:"column:external_id"`
	Ext          []byte    `gorm:"column:ext;type:jsonb"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

func (scaleUserRow) TableName() string { return "sys_users" }

type scaleMemRow struct {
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

func (scaleMemRow) TableName() string { return "sys_user_memberships" }

type scaleBindingRow struct {
	ID              string    `gorm:"column:id;primaryKey"`
	TenantID        string    `gorm:"column:tenant_id"`
	SubjectKind     string    `gorm:"column:subject_kind"`
	SubjectID       string    `gorm:"column:subject_id"`
	RoleID          string    `gorm:"column:role_id"`
	ScopeOrgID      *string   `gorm:"column:scope_org_id"`
	IncludeChildren bool      `gorm:"column:include_children"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (scaleBindingRow) TableName() string { return "authz_role_bindings" }

func seedScale(ctx context.Context, app *bootstrap.App) error {
	start := time.Now()
	db := app.DB.GORM

	// Ensure admin & demo have enterprise metadata fields
	_, _ = app.DB.Pool.Exec(ctx, `UPDATE sys_users SET code='EMP00000', gender='male', phone='13800000000', title='平台架构负责人', avatar_url='/api/v1/avatar/EMP00000' WHERE tenant_id='default' AND username='admin'`)
	_, _ = app.DB.Pool.Exec(ctx, `UPDATE sys_users SET code='EMP00000D', gender='female', phone='13800000001', title='普通业务专员', avatar_url='/api/v1/avatar/EMP00000D' WHERE tenant_id='default' AND username='demo'`)

	var existingOrgs, existingUsers int64
	_ = app.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sys_organizations WHERE tenant_id='default' AND code LIKE 'ENT-%'`).Scan(&existingOrgs)
	_ = app.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sys_users WHERE tenant_id='default' AND code LIKE 'EMP0%'`).Scan(&existingUsers)

	if existingOrgs >= 600 && existingUsers >= 10000 {
		slog.Info("scale dataset already present, skipping", "orgs", existingOrgs, "users", existingUsers)
		return nil
	}

	now := time.Now().UTC()

	// 1. Seed 16 realistic enterprise positions
	posDefs := [][3]string{
		{"POS-CEO", "集团总裁", "负责集团战略规划与全局经营"},
		{"POS-VP", "事业群副总裁", "分管事业群业务交付与研发"},
		{"POS-GM", "分公司总经理", "负责区域子公司经营管理"},
		{"POS-DIR", "中心总监", "负责研发/交付中心整体管理"},
		{"POS-MGR", "部门经理", "负责部门日常运作与团队管理"},
		{"POS-SEC", "科室主任", "负责专业科室技术与质量管理"},
		{"POS-TL", "敏捷小组长", "负责一线小组迭代交付"},
		{"POS-ARCH", "首席架构师", "负责核心平台与领域架构设计"},
		{"POS-FDE", "前线交付架构师 (FDE)", "负责客户现场方案设计与落地"},
		{"POS-SDE", "资深后端工程师", "负责 Go 微服务与分布式存储研发"},
		{"POS-FE", "资深前端工程师", "负责 React + TypeScript 交互研发"},
		{"POS-QA", "质量保障工程师", "负责自动化测试与发布门禁"},
		{"POS-OPS", "SRE 运维工程师", "负责容器集群与可观测性建设"},
		{"POS-PM", "高级产品经理", "负责企业产品规划与需求管理"},
		{"POS-SA", "解决方案顾问", "负责政企客户咨询与方案编写"},
		{"POS-HRBP", "人力资源伙伴", "负责组织发展与人才配置"},
	}
	var posRows []scalePosRow
	var posIDs []string
	for _, pd := range posDefs {
		pid := uuid.NewString()
		posIDs = append(posIDs, pid)
		posRows = append(posRows, scalePosRow{
			ID: pid, TenantID: "default", Code: pd[0], Name: pd[1], Description: pd[2],
			Status: "active", Source: "local", CreatedAt: now, UpdatedAt: now,
		})
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&posRows).Error; err != nil {
		return err
	}
	// Reload all position IDs
	posIDs = posIDs[:0]
	_ = db.WithContext(ctx).Model(&scalePosRow{}).Where("tenant_id = ?", "default").Pluck("id", &posIDs).Error

	// 2. Build 600 Organizations across 7 levels (depth 0..6):
	// L0=1, L1=5, L2=20, L3=60, L4=180, L5=180, L6=154 -> Total = 600
	orgs := make([]scaleOrgRow, 0, 600)
	addOrg := func(parent *scaleOrgRow, code, name, orgType, desc string, sort int) *scaleOrgRow {
		id := uuid.NewString()
		var parentID *string
		path := "/" + id + "/"
		depth := 0
		if parent != nil {
			pid := parent.ID
			parentID = &pid
			path = parent.Path + id + "/"
			depth = parent.Depth + 1
		}
		row := scaleOrgRow{
			ID: id, TenantID: "default", ParentID: parentID, Code: code, Name: name,
			OrgType: orgType, Description: desc, Path: path, Depth: depth, SortOrder: sort,
			Status: "active", Source: "local", Ext: []byte("{}"), CreatedAt: now, UpdatedAt: now,
		}
		orgs = append(orgs, row)
		return &orgs[len(orgs)-1]
	}

	if existingOrgs < 600 {
		root := addOrg(nil, "ENT-G00", "华盛数科控股集团", "group", "集团总部（L0 集团级）", 1)

		l1Names := []string{"政企数智事业群", "金融科技事业群", "智能制造事业群", "云网基础设施事业群", "全球交付与生态事业群"}
		l2Regions := []string{"华东", "华北", "华南", "西南"}
		l3Types := []string{"研发中心", "交付中心", "解决方案中心"}
		l4Depts := []string{"平台工程部", "数据智能部", "客户成功部"}
		l5Sections := []string{"核心架构科", "应用实施科", "质量保障科"}
		l6Teams := []string{"先锋一队", "攻坚二队", "交付三队"}

		var l1List, l2List, l3List, l4List, l5List []*scaleOrgRow

		for i, nm := range l1Names {
			o := addOrg(root, fmt.Sprintf("ENT-BG%02d", i+1), nm, "division", "一级业务事业群（L1）", i+1)
			l1List = append(l1List, o)
		}
		seq := 1
		for _, p := range l1List {
			pPrefix := string([]rune(p.Name)[:2])
			for j, reg := range l2Regions {
				o := addOrg(p, fmt.Sprintf("ENT-CO%03d", seq), fmt.Sprintf("%s%s子公司", reg, pPrefix), "company", "区域子公司（L2）", j+1)
				l2List = append(l2List, o)
				seq++
			}
		}
		seq = 1
		for _, p := range l2List {
			pPrefix := string([]rune(p.Name)[:4])
			for j, ct := range l3Types {
				o := addOrg(p, fmt.Sprintf("ENT-CT%03d", seq), fmt.Sprintf("%s-%s", pPrefix, ct), "center", "业务/技术中心（L3）", j+1)
				l3List = append(l3List, o)
				seq++
			}
		}
		seq = 1
		for _, p := range l3List {
			for j, dp := range l4Depts {
				o := addOrg(p, fmt.Sprintf("ENT-DP%03d", seq), fmt.Sprintf("%s(%03d)", dp, seq), "department", "职能与业务部门（L4）", j+1)
				l4List = append(l4List, o)
				seq++
			}
		}
		seq = 1
		for _, p := range l4List {
			sc := l5Sections[(seq-1)%len(l5Sections)]
			o := addOrg(p, fmt.Sprintf("ENT-SC%03d", seq), fmt.Sprintf("%s-%03d", sc, seq), "section", "专业科室（L5）", 1)
			l5List = append(l5List, o)
			seq++
		}
		// Remaining 154 teams at depth 6 (L6)
		for idx := 0; idx < 154; idx++ {
			p := l5List[idx%len(l5List)]
			tm := l6Teams[idx%len(l6Teams)]
			addOrg(p, fmt.Sprintf("ENT-TM%03d", idx+1), fmt.Sprintf("FDE%s-%03d", tm, idx+1), "team", "前线敏捷交付小组（L6）", idx+1)
		}

		if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&orgs, 200).Error; err != nil {
			return fmt.Errorf("batch insert orgs: %w", err)
		}
		slog.Info("seeded 7-level organizations", "count", len(orgs))
	} else {
		_ = db.WithContext(ctx).Where("tenant_id = ? AND code LIKE 'ENT-%'", "default").Order("depth ASC, code ASC").Find(&orgs).Error
	}

	// Ensure custom dept_manager role exists
	deptRole, err := app.Authz.Service.ListRoles(ctx, "default")
	if err != nil {
		return err
	}
	var userRoleID, adminRoleID, deptRoleID string
	for _, r := range deptRole {
		switch r.Code {
		case authzdomain.RoleUser:
			userRoleID = r.ID
		case authzdomain.RoleAdmin:
			adminRoleID = r.ID
		case "dept_manager":
			deptRoleID = r.ID
		}
	}
	if deptRoleID == "" {
		createdRole, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{
			TenantID:    "default",
			Code:        "dept_manager",
			Name:        "部门管理员",
			Description: "管理本部门及下级子部门的人员与组织",
			DataScope:   authzdomain.ScopeOrgAndChildren,
			Permissions: []string{"menu:dashboard", "menu:org", "menu:users", "menu:orgs", "org:user:read", "org:user:write", "org:org:read", "auth:me:read"},
		})
		if err != nil {
			return err
		}
		deptRoleID = createdRole.ID
	}

	if existingUsers >= 10000 {
		slog.Info("10,000 scale users already present")
		return nil
	}

	// 3. Precompute ONE Argon2id hash for batch speed (~40ms total instead of 400s)
	staffHash, err := orgdomain.HashPassword("Staff@123456")
	if err != nil {
		return err
	}

	surnames := []string{"张", "王", "李", "赵", "陈", "刘", "杨", "黄", "周", "吴", "徐", "孙", "胡", "朱", "高", "林", "何", "郭", "马", "罗", "梁", "宋", "郑", "谢", "韩", "唐", "冯", "于", "董", "萧"}
	givenMale := []string{"伟", "强", "磊", "洋", "勇", "军", "杰", "涛", "明", "超", "宇航", "子轩", "浩然", "志远", "泽宇", "博文", "明哲", "嘉诚", "俊杰", "思远"}
	givenFemale := []string{"敏", "静", "丽", "娜", "芳", "燕", "婷", "雪", "琳", "洁", "梓涵", "诗涵", "雨欣", "思琪", "若曦", "欣怡", "语嫣", "婉清", "雅婷", "梦琪"}
	titles := []string{"前线交付架构师", "资深研发工程师", "解决方案顾问", "高级产品经理", "测试工程师", "SRE工程师", "技术经理", "部门主管", "数据分析师", "前端架构师"}
	phonePrefixes := []string{"138", "139", "136", "137", "158", "186", "188", "199"}

	const totalUsers = 10000
	userRows := make([]scaleUserRow, 0, totalUsers)
	memRows := make([]scaleMemRow, 0, totalUsers)
	bindRows := make([]scaleBindingRow, 0, totalUsers+100)
	leaderUpdates := make(map[string]string) // orgID -> userID

	for i := 1; i <= totalUsers; i++ {
		uid := uuid.NewString()
		code := fmt.Sprintf("EMP%05d", i)
		username := fmt.Sprintf("staff_%05d", i)

		gender := "male"
		gList := givenMale
		if i%10 == 0 {
			gender = "unknown"
		} else if i%2 == 0 {
			gender = "female"
			gList = givenFemale
		}
		sn := surnames[i%len(surnames)]
		gn := gList[(i/len(surnames))%len(gList)]
		displayName := sn + gn

		orgIdx := (i - 1) % len(orgs)
		org := orgs[orgIdx]
		orgID := org.ID
		posID := posIDs[i%len(posIDs)]
		isLeader := false
		if _, hasLeader := leaderUpdates[orgID]; !hasLeader {
			leaderUpdates[orgID] = uid
			isLeader = true
		}

		phone := fmt.Sprintf("%s%08d", phonePrefixes[i%len(phonePrefixes)], 10000000+i)
		email := fmt.Sprintf("%s@huasheng-tech.cn", username)
		title := titles[i%len(titles)]
		if isLeader {
			title = org.Name + "负责人"
		}

		src := "local"
		if i%3 == 0 {
			src = "sync"
		} else if i%11 == 0 {
			src = "sso"
		}
		status := "active"
		if i%50 == 0 {
			status = "disabled"
		}

		userRows = append(userRows, scaleUserRow{
			ID: uid, TenantID: "default", Code: code, Username: username, DisplayName: displayName,
			Gender: gender, Email: email, Phone: phone, Title: title,
			AvatarURL: "/api/v1/avatar/" + code, PasswordHash: staffHash,
			Status: status, PrimaryOrgID: &orgID, Source: src, Ext: []byte("{}"),
			CreatedAt: now, UpdatedAt: now,
		})
		memRows = append(memRows, scaleMemRow{
			ID: uuid.NewString(), TenantID: "default", UserID: uid, OrgID: orgID,
			PositionID: &posID, IsPrimary: true, IsLeader: isLeader, Source: src, CreatedAt: now,
		})

		roleID := userRoleID
		var scopeOrg *string
		if isLeader && deptRoleID != "" && org.Depth >= 2 {
			roleID = deptRoleID
			scopeOrg = &orgID
		} else if i <= 5 && adminRoleID != "" {
			roleID = adminRoleID
		}
		bindRows = append(bindRows, scaleBindingRow{
			ID: uuid.NewString(), TenantID: "default", SubjectKind: "user", SubjectID: uid,
			RoleID: roleID, ScopeOrgID: scopeOrg, IncludeChildren: true, CreatedAt: now,
		})
	}

	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&userRows, 500).Error; err != nil {
		return fmt.Errorf("batch insert users: %w", err)
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&memRows, 500).Error; err != nil {
		return fmt.Errorf("batch insert memberships: %w", err)
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&bindRows, 500).Error; err != nil {
		return fmt.Errorf("batch insert bindings: %w", err)
	}

	// Batch update org leader_ids using a single SQL UNNEST statement
	orgIDArr := make([]string, 0, len(leaderUpdates))
	leaderIDArr := make([]string, 0, len(leaderUpdates))
	for oid, lid := range leaderUpdates {
		orgIDArr = append(orgIDArr, oid)
		leaderIDArr = append(leaderIDArr, lid)
	}
	if len(orgIDArr) > 0 {
		_, _ = app.DB.Pool.Exec(ctx, `
			UPDATE sys_organizations AS o
			SET leader_id = v.leader_id
			FROM UNNEST($1::text[], $2::text[]) AS v(org_id, leader_id)
			WHERE o.id = v.org_id
		`, orgIDArr, leaderIDArr)
	}

	slog.Info("seed-scale completed",
		"orgs", len(orgs),
		"users", len(userRows),
		"leaders_assigned", len(leaderUpdates),
		"elapsed", time.Since(start).String(),
	)
	return nil
}
