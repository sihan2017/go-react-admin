package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/infrastructure"
	"github.com/zhoujian/go-react-admin/server/internal/platform/scheduler"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

const TaskOrgSyncRun = "orgsync.run"

type OrgSyncService struct {
	repo  domain.Repository
	orgs  *orgapp.OrgService
	users *orgapp.UserService
	authz *authzapp.AuthzService
	http  *infrastructure.HTTPSource
	uow   uow.UnitOfWork
	bus   events.Bus
	sched *scheduler.Scheduler
}

func NewOrgSyncService(
	repo domain.Repository,
	orgs *orgapp.OrgService,
	users *orgapp.UserService,
	authz *authzapp.AuthzService,
	u uow.UnitOfWork,
	bus events.Bus,
	sched *scheduler.Scheduler,
) *OrgSyncService {
	svc := &OrgSyncService{
		repo:  repo,
		orgs:  orgs,
		users: users,
		authz: authz,
		http:  infrastructure.NewHTTPSource(),
		uow:   u,
		bus:   bus,
		sched: sched,
	}
	if sched != nil {
		sched.RegisterTask(TaskOrgSyncRun, func(ctx context.Context, payload json.RawMessage) error {
			var p struct {
				TenantID string `json:"tenant_id"`
				ConfigID string `json:"config_id"`
				Trigger  string `json:"trigger"`
			}
			_ = json.Unmarshal(payload, &p)
			if p.TenantID == "" {
				p.TenantID = "default"
			}
			if p.Trigger != "manual" {
				p.Trigger = "cron"
			}
			_, err := svc.Run(ctx, p.TenantID, p.ConfigID, p.Trigger, false, nil)
			return err
		})
	}
	return svc
}

func (s *OrgSyncService) ListConfigs(ctx context.Context, tenantID string) ([]domain.SyncConfig, error) {
	list, err := s.repo.ListConfigs(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].HTTPConfig.Token != "" {
			list[i].HTTPConfig.Token = "******"
		}
		if list[i].HTTPConfig.OAuth2Secret != "" {
			list[i].HTTPConfig.OAuth2Secret = "******"
		}
	}
	return list, nil
}

func (s *OrgSyncService) SaveConfig(ctx context.Context, cfg *domain.SyncConfig) error {
	now := time.Now().UTC()
	if cfg.ID == "" {
		cfg.ID = uuid.NewString()
		cfg.CreatedAt = now
	} else {
		// Secrets are write-only in the admin form: an empty value on update
		// keeps the previously stored credential instead of wiping it.
		existing, err := s.repo.FindConfigByID(ctx, cfg.TenantID, cfg.ID)
		if err != nil {
			return err
		}
		if existing == nil {
			return apperr.NotFound("sync config not found")
		}
		cfg.LastCursor, cfg.LastSyncedAt, cfg.CreatedAt = existing.LastCursor, existing.LastSyncedAt, existing.CreatedAt
		{
			if cfg.HTTPConfig.Token == "" && existing.HTTPConfig.Token != "" {
				cfg.HTTPConfig.Token = existing.HTTPConfig.Token
			}
			if cfg.HTTPConfig.OAuth2Secret == "" && existing.HTTPConfig.OAuth2Secret != "" {
				cfg.HTTPConfig.OAuth2Secret = existing.HTTPConfig.OAuth2Secret
			}
		}
	}
	if cfg.SourceType == "" {
		cfg.SourceType = "http"
	}
	if cfg.DefaultRole == "" {
		cfg.DefaultRole = authzdomain.RoleUser
	}
	if cfg.DefaultRole != authzdomain.RoleUser {
		return apperr.Validation("directory provisioning requires the base user role")
	}
	if cfg.HTTPConfig.PreviewLimit < 0 || cfg.HTTPConfig.PreviewLimit > 100 {
		return apperr.Validation("preview limit must be between 1 and 100")
	}
	if cfg.SafetyThreshold <= 0 {
		cfg.SafetyThreshold = 0.20
	}
	cfg.UpdatedAt = now
	return s.repo.SaveConfig(ctx, cfg)
}

func (s *OrgSyncService) GetConfig(ctx context.Context, tenantID, id string) (*domain.SyncConfig, error) {
	return s.repo.FindConfigByID(ctx, tenantID, id)
}

func (s *OrgSyncService) DeleteConfig(ctx context.Context, tenantID, id string) error {
	return s.repo.DeleteConfig(ctx, tenantID, id)
}

func (s *OrgSyncService) ListRuns(ctx context.Context, tenantID, configID string, limit int) ([]domain.SyncRun, error) {
	return s.repo.ListRuns(ctx, tenantID, configID, limit)
}

func (s *OrgSyncService) Preview(ctx context.Context, tenantID, configID string) (*domain.Preview, error) {
	cfg, err := s.repo.FindConfigByID(ctx, tenantID, configID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, apperr.NotFound("sync config not found")
	}
	if cfg.SourceType != "http" {
		return nil, apperr.Validation("sampling requires an HTTP sync config")
	}
	limit := cfg.HTTPConfig.PreviewLimit
	if limit == 0 {
		limit = 30
	}
	if cfg.HTTPConfig.PageSize > 0 {
		limit = min(limit, cfg.HTTPConfig.PageSize)
	}
	snapshot, err := s.http.Sample(ctx, *cfg, limit)
	if err != nil {
		return nil, apperr.BadRequest("sync preview failed: " + err.Error())
	}
	out := &domain.Preview{Limit: limit, Organizations: []domain.PreviewItem{}, Users: []domain.PreviewItem{}, MembershipsSkipped: cfg.HTTPConfig.MembersEndpoint != ""}
	for _, org := range snapshot.Organizations {
		out.Organizations = append(out.Organizations, domain.PreviewItem{Code: firstStr(org.Code, org.ExternalID), Name: org.Name})
	}
	for _, user := range snapshot.Users {
		out.Users = append(out.Users, domain.PreviewItem{Code: firstStr(user.Code, user.ExternalID), Name: user.DisplayName})
	}
	return out, nil
}

func (s *OrgSyncService) EnqueueAsyncRun(ctx context.Context, tenantID, configID string) (int64, error) {
	if s.sched == nil {
		return 0, apperr.Internal("scheduler unavailable", nil)
	}
	config, err := s.repo.FindConfigByID(ctx, tenantID, configID)
	if err != nil {
		return 0, err
	}
	if config == nil {
		return 0, apperr.NotFound("sync config not found")
	}
	if !config.Enabled || config.SourceType != "http" {
		return 0, apperr.Validation("background runs require an enabled HTTP sync config")
	}
	return s.sched.Enqueue(ctx, TaskOrgSyncRun, map[string]string{
		"tenant_id":   tenantID,
		"config_id":   configID,
		"config_name": config.Name,
		"trigger":     "manual",
	})
}

// Run executes (or dry-runs) an OrgSync from HTTPSource or an uploaded SyncSnapshot.
func (s *OrgSyncService) Run(
	ctx context.Context,
	tenantID, configID, triggerType string,
	dryRun bool,
	overrideSnap *domain.SyncSnapshot,
) (*domain.SyncRun, error) {
	cfg, err := s.repo.FindConfigByID(ctx, tenantID, configID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, apperr.NotFound("orgsync config not found")
	}

	now := time.Now().UTC()
	run := &domain.SyncRun{
		ID:          uuid.NewString(),
		TenantID:    tenantID,
		ConfigID:    cfg.ID,
		TriggerType: triggerType,
		DryRun:      dryRun,
		Status:      "running",
		StartedAt:   now,
	}
	if err := s.repo.CreateRun(ctx, run); err != nil {
		return nil, err
	}

	snap := overrideSnap
	if snap == nil {
		snap, err = s.http.Fetch(ctx, *cfg)
		if err != nil {
			fin := time.Now().UTC()
			run.Status = "failed"
			run.ErrorMsg = err.Error()
			run.FinishedAt = &fin
			_ = s.repo.UpdateRun(ctx, run)
			return run, err
		}
	}

	diff, err := s.computeDiff(ctx, tenantID, cfg.ID, snap, cfg.SafetyThreshold)
	if err != nil {
		fin := time.Now().UTC()
		run.Status = "failed"
		run.ErrorMsg = err.Error()
		run.FinishedAt = &fin
		_ = s.repo.UpdateRun(ctx, run)
		return run, err
	}

	run.DiffReport = *diff
	run.Summary = map[string]any{
		"orgs_total":      len(snap.Organizations),
		"positions_total": len(snap.Positions),
		"users_total":     len(snap.Users),
		"disabled_ratio":  diff.DisabledRatio,
		"default_role":    cfg.DefaultRole,
	}

	if dryRun {
		fin := time.Now().UTC()
		run.Status = "completed"
		run.FinishedAt = &fin
		_ = s.repo.UpdateRun(ctx, run)
		return run, nil
	}

	// Safety threshold guard: require manual confirmation when disables exceed threshold
	if diff.ThresholdHit {
		fin := time.Now().UTC()
		run.Status = "pending_approval"
		run.Snapshot = snap
		run.FinishedAt = &fin
		_ = s.repo.UpdateRun(ctx, run)
		return run, nil
	}

	if err := s.applySnapshot(ctx, tenantID, cfg, snap); err != nil {
		fin := time.Now().UTC()
		run.Status = "failed"
		run.ErrorMsg = err.Error()
		run.FinishedAt = &fin
		_ = s.repo.UpdateRun(ctx, run)
		return run, err
	}

	fin := time.Now().UTC()
	run.Status = "completed"
	run.FinishedAt = &fin
	_ = s.repo.UpdateRun(ctx, run)

	if snap.NextCursor != "" {
		cfg.LastCursor = snap.NextCursor
	}
	cfg.LastSyncedAt = &fin
	_ = s.repo.SaveConfig(ctx, cfg)
	return run, nil
}

// ApproveRun applies a run that was paused in pending_approval due to safety threshold.
func (s *OrgSyncService) ApproveRun(ctx context.Context, tenantID, runID string) (*domain.SyncRun, error) {
	run, err := s.repo.FindRunByID(ctx, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, apperr.NotFound("orgsync run not found")
	}
	if run.Status != "pending_approval" || run.Snapshot == nil {
		return nil, apperr.Conflict("run is not awaiting approval")
	}
	cfg, err := s.repo.FindConfigByID(ctx, tenantID, run.ConfigID)
	if err != nil || cfg == nil {
		return nil, apperr.NotFound("orgsync config not found")
	}
	if err := s.applySnapshot(ctx, tenantID, cfg, run.Snapshot); err != nil {
		return nil, err
	}
	fin := time.Now().UTC()
	run.Status = "completed"
	run.Snapshot = nil
	run.FinishedAt = &fin
	_ = s.repo.UpdateRun(ctx, run)
	cfg.LastSyncedAt = &fin
	_ = s.repo.SaveConfig(ctx, cfg)
	return run, nil
}

func (s *OrgSyncService) computeDiff(ctx context.Context, tenantID, configID string, snap *domain.SyncSnapshot, threshold float64) (*domain.DiffReport, error) {
	diff := &domain.DiffReport{}

	existingOrgs, err := s.orgs.ListOrgs(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	orgByExt := make(map[string]orgdomain.Organization)
	for _, o := range existingOrgs {
		if o.Source == orgdomain.SourceSync && (o.SyncConfigID == configID || o.SyncConfigID == "") && o.ExternalID != "" {
			orgByExt[o.ExternalID] = o
		}
	}
	seenOrgs := make(map[string]struct{})
	for _, so := range snap.Organizations {
		seenOrgs[so.ExternalID] = struct{}{}
		diff.Orgs.Total++
		if _, ok := orgByExt[so.ExternalID]; !ok {
			diff.Orgs.Create++
			diff.Items = append(diff.Items, domain.DiffItem{Entity: "org", Action: "create", ExternalID: so.ExternalID, Name: so.Name})
		} else {
			diff.Orgs.Update++
		}
	}

	existingUsers, err := s.users.ListBySource(ctx, tenantID, orgdomain.SourceSync)
	if err != nil {
		return nil, err
	}
	userByExt := make(map[string]orgdomain.User)
	directoryUserCount := 0
	for _, u := range existingUsers {
		if u.SyncConfigID == configID {
			directoryUserCount++
		}
		if u.ExternalID != "" && (u.SyncConfigID == configID || u.SyncConfigID == "") {
			userByExt[u.ExternalID] = u
		}
	}
	seenUsers := make(map[string]struct{})
	for _, su := range snap.Users {
		seenUsers[su.ExternalID] = struct{}{}
		diff.Users.Total++
		if _, ok := userByExt[su.ExternalID]; !ok {
			diff.Users.Create++
			diff.Items = append(diff.Items, domain.DiffItem{Entity: "user", Action: "create", ExternalID: su.ExternalID, Name: su.DisplayName})
		} else {
			diff.Users.Update++
		}
	}

	if snap.FullSync && directoryUserCount > 0 {
		for extID, u := range userByExt {
			if _, ok := seenUsers[extID]; !ok && u.SyncConfigID == configID && u.Status == orgdomain.StatusActive {
				diff.Users.Disable++
				diff.Items = append(diff.Items, domain.DiffItem{Entity: "user", Action: "disable", ExternalID: extID, Name: u.DisplayName})
			}
		}
		diff.DisabledRatio = float64(diff.Users.Disable) / float64(directoryUserCount)
		if threshold > 0 && diff.DisabledRatio > threshold {
			diff.ThresholdHit = true
		}
	}
	if snap.FullSync {
		for extID, o := range orgByExt {
			if _, ok := seenOrgs[extID]; !ok && o.SyncConfigID == configID && o.Status == orgdomain.StatusActive {
				diff.Orgs.Disable++
				diff.Items = append(diff.Items, domain.DiffItem{Entity: "org", Action: "disable", ExternalID: extID, Name: o.Name})
			}
		}
	}
	return diff, nil
}

func (s *OrgSyncService) applySnapshot(ctx context.Context, tenantID string, cfg *domain.SyncConfig, snap *domain.SyncSnapshot) error {
	return s.authz.WithAuthorizationLock(ctx, tenantID, true, func(txCtx context.Context, _ int64) error {
		now := time.Now().UTC()

		// Preload existing orgs once: parent resolution below hits this map
		// instead of one query per record.
		existingOrgs, err := s.orgs.ListOrgs(txCtx, tenantID)
		if err != nil {
			return err
		}
		orgByExt := make(map[string]*orgdomain.Organization, len(existingOrgs))
		for i := range existingOrgs {
			if existingOrgs[i].ExternalID != "" {
				orgByExt[existingOrgs[i].ExternalID] = &existingOrgs[i]
			}
		}

		// 1. Topological sort of organizations (parents before children)
		sortedOrgs := topoSortOrgs(snap.Organizations)
		orgExtToLocal := make(map[string]*orgdomain.Organization, len(sortedOrgs))

		for _, so := range sortedOrgs {
			var parentID *string
			var parentOrg *orgdomain.Organization
			if so.ParentExternalID != "" {
				if p, ok := orgExtToLocal[so.ParentExternalID]; ok {
					parentOrg = p
				} else if p, ok := orgByExt[so.ParentExternalID]; ok && (p.SyncConfigID == cfg.ID || (p.Source == orgdomain.SourceSync && p.SyncConfigID == "")) {
					parentOrg = p
				}
				if parentOrg != nil {
					pid := parentOrg.ID
					parentID = &pid
				}
			}

			id := uuid.NewString()
			createdAt := now
			if existing, ok := orgByExt[so.ExternalID]; ok {
				if existing.Source != orgdomain.SourceSync || (existing.SyncConfigID != "" && existing.SyncConfigID != cfg.ID) {
					return apperr.Conflict("an organization external ID belongs to another directory")
				}
				id = existing.ID
				createdAt = existing.CreatedAt
			}
			path, depth := orgdomain.BuildPath(id, parentOrg)
			status := orgdomain.StatusActive
			if strings.EqualFold(so.Status, "disabled") {
				status = orgdomain.StatusDisabled
			}
			orgEntity := &orgdomain.Organization{
				ID: id, TenantID: tenantID, ParentID: parentID,
				Code: firstStr(so.Code, so.ExternalID), Name: so.Name,
				Path: path, Depth: depth, SortOrder: so.SortOrder, Status: status,
				Source: orgdomain.SourceSync, ExternalID: so.ExternalID, SyncConfigID: cfg.ID, Ext: so.Ext,
				CreatedAt: createdAt, UpdatedAt: now,
			}
			if err := s.orgs.UpsertSyncedOrg(txCtx, orgEntity); err != nil {
				return err
			}
			orgExtToLocal[so.ExternalID] = orgEntity
		}

		// 2. Positions
		posExtToLocal := make(map[string]string)
		for _, sp := range snap.Positions {
			existing, err := s.orgs.FindPositionByExternalID(txCtx, tenantID, sp.ExternalID)
			if err != nil {
				return err
			}
			id := uuid.NewString()
			createdAt := now
			if existing != nil {
				id = existing.ID
				createdAt = existing.CreatedAt
			}
			posEntity := &orgdomain.Position{
				ID: id, TenantID: tenantID, Code: firstStr(sp.Code, sp.ExternalID),
				Name: sp.Name, Description: sp.Description, Status: orgdomain.StatusActive,
				Source: orgdomain.SourceSync, ExternalID: sp.ExternalID,
				CreatedAt: createdAt, UpdatedAt: now,
			}
			if err := s.orgs.UpsertSyncedPosition(txCtx, posEntity); err != nil {
				return err
			}
			posExtToLocal[sp.ExternalID] = posEntity.ID
		}

		// 3. Users — preload all tenant users once, resolve create-vs-update in
		// memory, then batch-insert new accounts and batch-assign default roles.
		// This keeps directory syncs of tens of thousands of accounts at a
		// handful of multi-row statements instead of O(N) round-trips.
		userExtToLocal := make(map[string]string, len(snap.Users))
		seenUsers := make(map[string]struct{}, len(snap.Users))
		defaultRole := authzdomain.RoleUser

		allUsers, err := s.users.ListAll(txCtx, tenantID)
		if err != nil {
			return err
		}
		userByExt := make(map[string]*orgdomain.User, len(allUsers))
		userByUsername := make(map[string]*orgdomain.User, len(allUsers))
		for i := range allUsers {
			u := &allUsers[i]
			if u.ExternalID != "" {
				userByExt[u.ExternalID] = u
			}
			if u.Username != "" {
				if _, ok := userByUsername[u.Username]; !ok {
					userByUsername[u.Username] = u
				}
			}
		}

		var toCreate []*orgdomain.User
		var createdIDs []string
		var toUpdate []orgapp.UpdateUserInput
		skippedConflicts := 0

		// Uniqueness guards: usernames/codes already taken (DB or earlier in
		// this batch) cannot be re-created without violating unique indexes.
		usedUsernames := make(map[string]struct{}, len(allUsers))
		usedCodes := make(map[string]struct{}, len(allUsers))
		for i := range allUsers {
			if allUsers[i].Username != "" {
				usedUsernames[allUsers[i].Username] = struct{}{}
			}
			if allUsers[i].Code != "" {
				usedCodes[allUsers[i].Code] = struct{}{}
			}
		}

		for _, su := range snap.Users {
			seenUsers[su.ExternalID] = struct{}{}
			var primaryOrgID *string
			if su.PrimaryOrgExternalID != "" {
				if o, ok := orgExtToLocal[su.PrimaryOrgExternalID]; ok {
					oid := o.ID
					primaryOrgID = &oid
				}
			}
			status := orgdomain.StatusActive
			if strings.EqualFold(su.Status, "disabled") {
				status = orgdomain.StatusDisabled
			}

			existing := userByExt[su.ExternalID]
			if existing != nil && (existing.Source != orgdomain.SourceSync || (existing.SyncConfigID != "" && existing.SyncConfigID != cfg.ID)) {
				return apperr.Conflict("a personnel external ID belongs to another directory")
			}
			if existing == nil && su.Username != "" {
				existing = userByUsername[su.Username]
			}

			if existing == nil {
				username := firstStr(su.Username, su.ExternalID)
				code := firstStr(su.Code, su.ExternalID)
				if _, taken := usedUsernames[username]; taken {
					skippedConflicts++
					continue
				}
				if _, taken := usedCodes[code]; taken {
					skippedConflicts++
					continue
				}
				usedUsernames[username] = struct{}{}
				usedCodes[code] = struct{}{}
				u := &orgdomain.User{
					ID: uuid.NewString(), TenantID: tenantID,
					Code:         code,
					Username:     username,
					DisplayName:  firstStr(su.DisplayName, su.Username),
					Gender:       orgdomain.GenderUnknown,
					Email:        su.Email,
					Phone:        su.Phone,
					AvatarURL:    su.AvatarURL,
					Status:       status,
					PrimaryOrgID: primaryOrgID,
					Source:       orgdomain.SourceSync,
					ExternalID:   su.ExternalID,
					SyncConfigID: cfg.ID,
					Ext:          su.Ext,
					CreatedAt:    now, UpdatedAt: now,
				}
				if u.DisplayName == "" {
					u.DisplayName = u.Username
				}
				if u.AvatarURL == "" {
					u.AvatarURL = "/api/v1/avatar/" + u.Code
				}
				toCreate = append(toCreate, u)
				createdIDs = append(createdIDs, u.ID)
				userExtToLocal[su.ExternalID] = u.ID
				continue
			}

			userExtToLocal[su.ExternalID] = existing.ID
			// Only write rows the snapshot actually changes.
			code := firstStr(su.Code, existing.Code)
			displayName := firstStr(su.DisplayName, existing.DisplayName)
			avatar := su.AvatarURL
			if avatar == "" {
				avatar = existing.AvatarURL
			}
			primaryChanged := (existing.PrimaryOrgID == nil) != (primaryOrgID == nil) ||
				(primaryOrgID != nil && existing.PrimaryOrgID != nil && *existing.PrimaryOrgID != *primaryOrgID)
			if existing.DisplayName == displayName && existing.Email == su.Email &&
				existing.Phone == su.Phone && existing.Status == status &&
				existing.Code == code && existing.AvatarURL == avatar &&
				!primaryChanged && existing.SyncConfigID == cfg.ID && extEqual(existing.Ext, su.Ext) {
				continue
			}
			upd := orgapp.UpdateUserInput{
				TenantID: tenantID, ID: existing.ID, SyncConfigID: &cfg.ID,
				Code: &code, DisplayName: &displayName, Email: &su.Email, Phone: &su.Phone,
				AvatarURL: &avatar, Status: &status, Ext: su.Ext,
			}
			if primaryChanged {
				upd.PrimaryOrgID = primaryOrgID
			}
			toUpdate = append(toUpdate, upd)
		}

		if len(toCreate) > 0 {
			if err := s.authz.ValidateBaseRole(txCtx, tenantID); err != nil {
				return err
			}
			if err := s.users.BulkCreateSyncedUsers(txCtx, toCreate); err != nil {
				return err
			}
			if err := s.authz.EnsureSubjectsHaveRoleCode(txCtx, tenantID, principal.KindUser, createdIDs, defaultRole, "directory_sync"); err != nil {
				return fmt.Errorf("assign default role %s: %w", defaultRole, err)
			}
		}
		for i := range toUpdate {
			if toUpdate[i].Status != nil && *toUpdate[i].Status != orgdomain.StatusActive || toUpdate[i].PrimaryOrgID != nil {
				protected, err := s.authz.IsSuperTarget(txCtx, tenantID, toUpdate[i].ID)
				if err != nil {
					return err
				}
				if protected {
					toUpdate[i].Status, toUpdate[i].PrimaryOrgID = nil, nil
				}
			}
			if _, err := s.users.UpdateUser(txCtx, toUpdate[i]); err != nil {
				// A conflicting single-row update (e.g. code taken meanwhile)
				// must not abort the whole directory sync.
				slog.Warn("orgsync: user update skipped", "user_id", toUpdate[i].ID, "error", err)
			}
		}
		if skippedConflicts > 0 {
			slog.Warn("orgsync: skipped users due to username/code conflicts",
				"config_id", cfg.ID, "skipped", skippedConflicts)
		}

		// 3.5 Resolve synced org leaders now that users exist (leader refs were
		// reconciled to user external ids by the source).
		for _, so := range snap.Organizations {
			if so.LeaderExternalID == "" {
				continue
			}
			uid, ok := userExtToLocal[so.LeaderExternalID]
			if !ok {
				continue
			}
			org, ok := orgExtToLocal[so.ExternalID]
			if !ok || org == nil {
				continue
			}
			if org.LeaderID != nil && *org.LeaderID == uid {
				continue
			}
			org.LeaderID = &uid
			org.UpdatedAt = now
			if err := s.orgs.UpsertSyncedOrg(txCtx, org); err != nil {
				return err
			}
		}

		// 4. Memberships — bulk delete for affected users + bulk insert,
		// replacing the previous per-user DELETE/INSERT round-trips.
		allMemberships := make([]orgdomain.Membership, 0, len(snap.Memberships))
		var memberUserIDs []string
		memberUserSet := make(map[string]struct{})
		for _, sm := range snap.Memberships {
			uid := userExtToLocal[sm.UserExternalID]
			if uid == "" {
				continue
			}
			var oid string
			if o, ok := orgExtToLocal[sm.OrgExternalID]; ok {
				oid = o.ID
			}
			if oid == "" {
				continue
			}
			var pid *string
			if posID, ok := posExtToLocal[sm.PositionExternalID]; ok && posID != "" {
				pid = &posID
			}
			if _, ok := memberUserSet[uid]; !ok {
				memberUserSet[uid] = struct{}{}
				memberUserIDs = append(memberUserIDs, uid)
			}
			allMemberships = append(allMemberships, orgdomain.Membership{
				ID: uuid.NewString(), TenantID: tenantID, UserID: uid, OrgID: oid,
				PositionID: pid, IsPrimary: sm.IsPrimary, IsLeader: sm.IsLeader,
				Source: orgdomain.SourceSync, CreatedAt: now,
			})
		}
		if err := s.users.DeleteMembershipsByUserIDs(txCtx, tenantID, memberUserIDs); err != nil {
			return err
		}
		if err := s.users.BulkCreateMemberships(txCtx, allMemberships); err != nil {
			return err
		}

		// 5. Disable missing synced orgs and users on full sync (never hard-delete)
		if snap.FullSync {
			seenOrgs := make(map[string]struct{}, len(snap.Organizations))
			for _, so := range snap.Organizations {
				seenOrgs[so.ExternalID] = struct{}{}
			}
			allOrgs, err := s.orgs.ListOrgs(txCtx, tenantID)
			if err != nil {
				return err
			}
			for _, eo := range allOrgs {
				if eo.Source != orgdomain.SourceSync || eo.SyncConfigID != cfg.ID || eo.ExternalID == "" {
					continue
				}
				if _, ok := seenOrgs[eo.ExternalID]; ok || eo.Status != orgdomain.StatusActive {
					continue
				}
				eo.Status = orgdomain.StatusDisabled
				eo.UpdatedAt = now
				if err := s.orgs.UpsertSyncedOrg(txCtx, &eo); err != nil {
					return err
				}
			}

			existingSynced, err := s.users.ListBySource(txCtx, tenantID, orgdomain.SourceSync)
			if err != nil {
				return err
			}
			disabled := orgdomain.StatusDisabled
			for _, eu := range existingSynced {
				if _, ok := seenUsers[eu.ExternalID]; !ok && eu.SyncConfigID == cfg.ID && eu.Status == orgdomain.StatusActive {
					protected, err := s.authz.IsSuperTarget(txCtx, tenantID, eu.ID)
					if err != nil {
						return err
					}
					if protected {
						continue
					}
					if _, err := s.users.UpdateUser(txCtx, orgapp.UpdateUserInput{
						TenantID: tenantID, ID: eu.ID, Status: &disabled,
					}); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

func topoSortOrgs(orgs []domain.SyncOrg) []domain.SyncOrg {
	remaining := append([]domain.SyncOrg(nil), orgs...)
	out := make([]domain.SyncOrg, 0, len(orgs))
	placed := make(map[string]bool)
	allExt := make(map[string]bool)
	for _, o := range orgs {
		allExt[o.ExternalID] = true
	}

	for len(remaining) > 0 {
		var next []domain.SyncOrg
		progressed := false
		for _, o := range remaining {
			if o.ParentExternalID == "" || !allExt[o.ParentExternalID] || placed[o.ParentExternalID] {
				out = append(out, o)
				placed[o.ExternalID] = true
				progressed = true
			} else {
				next = append(next, o)
			}
		}
		if !progressed {
			out = append(out, remaining...)
			break
		}
		remaining = next
	}
	return out
}

func firstStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// extEqual compares two Ext maps by canonical JSON (empty maps are equal).
func extEqual(a, b map[string]any) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}
