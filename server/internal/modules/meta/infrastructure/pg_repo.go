package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
)

type PgDynamicRepository struct {
	pool *pgxpool.Pool
}

func NewPgDynamicRepository(pool *pgxpool.Pool) *PgDynamicRepository {
	return &PgDynamicRepository{pool: pool}
}

type storedSchema struct {
	Fields      []domain.FieldDef       `json:"fields"`
	Validations []domain.ValidationRule `json:"validations,omitempty"`
}

func (r *PgDynamicRepository) CreateModelDef(ctx context.Context, def *domain.ModelDef) error {
	return r.persistModelDef(ctx, def, 0)
}

func (r *PgDynamicRepository) UpdateModelDef(ctx context.Context, def *domain.ModelDef, expectedVersion int) error {
	return r.persistModelDef(ctx, def, expectedVersion)
}

func (r *PgDynamicRepository) persistModelDef(ctx context.Context, def *domain.ModelDef, expectedVersion int) error {
	if def.TenantID == "" {
		def.TenantID = "default"
	}
	if def.ID == "" {
		def.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if def.CreatedAt.IsZero() {
		def.CreatedAt = now
	}
	def.UpdatedAt = now
	if def.Version <= 0 {
		def.Version = 1
	}
	if def.Status == "" {
		def.Status = "draft"
	}
	if def.Icon == "" {
		def.Icon = "Database"
	}
	if def.StorageStrategy == domain.StorageTable && def.TableName == "" {
		def.TableName = physicalTableName(def.Name)
	}

	rawSchema, err := json.Marshal(storedSchema{
		Fields:      def.Fields,
		Validations: def.Validations,
	})
	if err != nil {
		return err
	}

	args := []any{def.ID, def.TenantID, def.Name, def.DisplayName, def.DisplayNameEn, def.Description, def.Icon,
		string(def.StorageStrategy), def.TableName, def.Version, rawSchema, def.Status, def.ExposeMenu, def.CreatedAt, def.UpdatedAt}
	query := `INSERT INTO meta_models (
		id, tenant_id, name, display_name, display_name_en, description, icon,
		storage_strategy, table_name, version, schema_def, status, expose_menu, created_at, updated_at
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	ON CONFLICT (tenant_id, name) DO NOTHING`
	if expectedVersion > 0 {
		query = `UPDATE meta_models SET
			display_name=$4, display_name_en=$5, description=$6, icon=$7,
			storage_strategy=$8, table_name=$9, version=$10, schema_def=$11,
			status=$12, expose_menu=$13, updated_at=$14
		WHERE id=$1 AND tenant_id=$2 AND name=$3 AND version=$15`
		args[13], args[14] = def.UpdatedAt, expectedVersion
	}
	tag, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		if expectedVersion > 0 {
			return apperr.Conflict("the model definition has changed")
		}
		return apperr.Conflict("the model name already exists")
	}

	if def.StorageStrategy == domain.StorageTable {
		if err := r.EnsurePhysicalTable(ctx, *def); err != nil {
			return err
		}
	}
	return nil
}

func (r *PgDynamicRepository) GetModelDef(ctx context.Context, tenantID, name string) (*domain.ModelDef, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	var m domain.ModelDef
	var strategy string
	var rawSchema []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, display_name, display_name_en, description, icon,
		       storage_strategy, table_name, version, schema_def, status, expose_menu, created_at, updated_at
		FROM meta_models
		WHERE tenant_id = $1 AND name = $2
	`, tenantID, name).Scan(
		&m.ID, &m.TenantID, &m.Name, &m.DisplayName, &m.DisplayNameEn, &m.Description, &m.Icon,
		&strategy, &m.TableName, &m.Version, &rawSchema, &m.Status, &m.ExposeMenu, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	m.StorageStrategy = domain.StorageStrategy(strategy)
	var ss storedSchema
	if len(rawSchema) > 0 {
		_ = json.Unmarshal(rawSchema, &ss)
	}
	m.Fields = ss.Fields
	m.Validations = ss.Validations
	return &m, nil
}

func (r *PgDynamicRepository) ListModelDefs(ctx context.Context, tenantID string) ([]domain.ModelDef, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, tenant_id, name, display_name, display_name_en, description, icon,
		       storage_strategy, table_name, version, schema_def, status, expose_menu, created_at, updated_at
		FROM meta_models
		WHERE tenant_id = $1
		ORDER BY created_at ASC, name ASC
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ModelDef
	for rows.Next() {
		var m domain.ModelDef
		var strategy string
		var rawSchema []byte
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.Name, &m.DisplayName, &m.DisplayNameEn, &m.Description, &m.Icon,
			&strategy, &m.TableName, &m.Version, &rawSchema, &m.Status, &m.ExposeMenu, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		m.StorageStrategy = domain.StorageStrategy(strategy)
		var ss storedSchema
		if len(rawSchema) > 0 {
			_ = json.Unmarshal(rawSchema, &ss)
		}
		m.Fields = ss.Fields
		m.Validations = ss.Validations
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *PgDynamicRepository) DeleteModelDef(ctx context.Context, tenantID, name string) error {
	if tenantID == "" {
		tenantID = "default"
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM meta_models WHERE tenant_id = $1 AND name = $2`, tenantID, name)
	return err
}

func physicalTableName(modelName string) string {
	return "dyn_t_" + modelName
}

func physicalColName(fieldName string) string {
	return "c_" + fieldName
}

func pgColumnType(ft domain.FieldType) string {
	switch ft {
	case domain.FieldNumber:
		return "DOUBLE PRECISION"
	case domain.FieldBoolean:
		return "BOOLEAN"
	case domain.FieldDateTime:
		return "TIMESTAMPTZ"
	default:
		return "TEXT"
	}
}

func buildDDLStatements(def domain.ModelDef) ([]string, error) {
	if err := domain.ValidateIdent(def.Name); err != nil {
		return nil, err
	}
	tbl := physicalTableName(def.Name)
	var stmts []string

	stmts = append(stmts, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
    id         VARCHAR(64) PRIMARY KEY,
    tenant_id  VARCHAR(64) NOT NULL DEFAULT 'default',
    org_id     VARCHAR(64) NULL,
    owner_id   VARCHAR(64) NOT NULL DEFAULT '',
    version    INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`, tbl))
	stmts = append(stmts, fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_tenant_created ON %s(tenant_id, created_at DESC)`, tbl, tbl))
	stmts = append(stmts, fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_tenant_org ON %s(tenant_id, org_id)`, tbl, tbl))

	for _, f := range def.Fields {
		if err := domain.ValidateIdent(f.Name); err != nil {
			return nil, err
		}
		col := physicalColName(f.Name)
		pgt := pgColumnType(f.Type)
		stmts = append(stmts, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s`, tbl, col, pgt))
		if f.Indexed || f.Unique {
			stmts = append(stmts, fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_%s ON %s(tenant_id, %s)`, tbl, f.Name, tbl, col))
		}
	}
	return stmts, nil
}

func (r *PgDynamicRepository) PreviewDDL(def domain.ModelDef) (string, error) {
	stmts, err := buildDDLStatements(def)
	if err != nil {
		return "", err
	}
	return strings.Join(stmts, ";\n\n") + ";\n", nil
}

func (r *PgDynamicRepository) EnsurePhysicalTable(ctx context.Context, def domain.ModelDef) error {
	stmts, err := buildDDLStatements(def)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return fmt.Errorf("exec ddl (%s): %w", s, err)
		}
	}
	return tx.Commit(ctx)
}

func (r *PgDynamicRepository) MaterializeToTable(ctx context.Context, def *domain.ModelDef) (int64, error) {
	if def.TenantID == "" {
		def.TenantID = "default"
	}
	stmts, err := buildDDLStatements(*def)
	if err != nil {
		return 0, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return 0, err
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT id, tenant_id, org_id, owner_id, data, version, created_at, updated_at
		FROM meta_records
		WHERE tenant_id = $1 AND model_name = $2
	`, def.TenantID, def.Name)
	if err != nil {
		return 0, err
	}

	var items []domain.Record
	for rows.Next() {
		var rec domain.Record
		var raw []byte
		if err := rows.Scan(&rec.ID, &rec.TenantID, &rec.OrgID, &rec.OwnerID, &raw, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			rows.Close()
			return 0, err
		}
		rec.ModelName = def.Name
		rec.Data = map[string]any{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.Data)
		}
		items = append(items, rec)
	}
	rows.Close()

	tbl := physicalTableName(def.Name)
	var migrated int64
	for _, rec := range items {
		if err := insertPhysicalRow(ctx, tx, tbl, *def, &rec); err != nil {
			return 0, err
		}
		migrated++
	}

	if _, err := tx.Exec(ctx, `DELETE FROM meta_records WHERE tenant_id = $1 AND model_name = $2`, def.TenantID, def.Name); err != nil {
		return 0, err
	}

	def.StorageStrategy = domain.StorageTable
	def.TableName = tbl
	def.Version++
	def.UpdatedAt = time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		UPDATE meta_models
		SET storage_strategy = 'table', table_name = $3, version = $4, updated_at = $5
		WHERE tenant_id = $1 AND name = $2
	`, def.TenantID, def.Name, def.TableName, def.Version, def.UpdatedAt); err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return migrated, nil
}

func (r *PgDynamicRepository) CountRecordsByModel(ctx context.Context, tenantID string, models []domain.ModelDef) (map[string]int64, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	counts := make(map[string]int64, len(models))

	rows, err := r.pool.Query(ctx, `
		SELECT model_name, COUNT(*) FROM meta_records WHERE tenant_id = $1 GROUP BY model_name
	`, tenantID)
	if err == nil {
		for rows.Next() {
			var name string
			var cnt int64
			if rows.Scan(&name, &cnt) == nil {
				counts[name] = cnt
			}
		}
		rows.Close()
	}

	for _, m := range models {
		if m.StorageStrategy == domain.StorageTable && domain.ValidateIdent(m.Name) == nil {
			tbl := physicalTableName(m.Name)
			var cnt int64
			if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE tenant_id = $1`, tbl), tenantID).Scan(&cnt); err == nil {
				counts[m.Name] = cnt
			}
		}
	}
	return counts, nil
}

func (r *PgDynamicRepository) checkUnique(ctx context.Context, def domain.ModelDef, rec *domain.Record, excludeID string) error {
	for _, f := range def.Fields {
		if !f.Unique {
			continue
		}
		val, ok := rec.Data[f.Name]
		if !ok || val == nil || fmt.Sprint(val) == "" {
			continue
		}
		var exists int
		if def.StorageStrategy == domain.StorageTable {
			tbl := physicalTableName(def.Name)
			col := physicalColName(f.Name)
			err := r.pool.QueryRow(ctx, fmt.Sprintf(
				`SELECT 1 FROM %s WHERE tenant_id = $1 AND %s = $2 AND id <> $3 LIMIT 1`, tbl, col,
			), rec.TenantID, typedArg(f, val), excludeID).Scan(&exists)
			if err == nil {
				return apperr.Conflict(fmt.Sprintf("%s (%v) already exists", f.Label, val))
			}
		} else {
			err := r.pool.QueryRow(ctx, `
				SELECT 1 FROM meta_records
				WHERE tenant_id = $1 AND model_name = $2 AND data->>$3 = $4 AND id <> $5
				LIMIT 1
			`, rec.TenantID, def.Name, f.Name, fmt.Sprint(val), excludeID).Scan(&exists)
			if err == nil {
				return apperr.Conflict(fmt.Sprintf("%s (%v) already exists", f.Label, val))
			}
		}
	}
	return nil
}

func (r *PgDynamicRepository) CreateRecord(ctx context.Context, def domain.ModelDef, rec *domain.Record) error {
	if rec.TenantID == "" {
		rec.TenantID = "default"
	}
	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	rec.UpdatedAt = now
	if rec.Version <= 0 {
		rec.Version = 1
	}

	if err := r.checkUnique(ctx, def, rec, ""); err != nil {
		return err
	}

	if def.StorageStrategy == domain.StorageTable {
		return insertPhysicalRow(ctx, r.pool, physicalTableName(def.Name), def, rec)
	}

	raw, err := json.Marshal(rec.Data)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO meta_records (id, tenant_id, model_name, org_id, owner_id, data, version, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, rec.ID, rec.TenantID, def.Name, rec.OrgID, rec.OwnerID, raw, rec.Version, rec.CreatedAt, rec.UpdatedAt)
	return err
}

func (r *PgDynamicRepository) UpdateRecord(ctx context.Context, def domain.ModelDef, rec *domain.Record) error {
	if err := r.checkUnique(ctx, def, rec, rec.ID); err != nil {
		return err
	}
	rec.UpdatedAt = time.Now().UTC()
	rec.Version++

	if def.StorageStrategy == domain.StorageTable {
		tbl := physicalTableName(def.Name)
		sets := []string{"org_id = $1", "owner_id = $2", "version = $3", "updated_at = $4"}
		args := []any{rec.OrgID, rec.OwnerID, rec.Version, rec.UpdatedAt}
		idx := 5
		for _, f := range def.Fields {
			if err := domain.ValidateIdent(f.Name); err != nil {
				return err
			}
			sets = append(sets, fmt.Sprintf("%s = $%d", physicalColName(f.Name), idx))
			args = append(args, typedArg(f, rec.Data[f.Name]))
			idx++
		}
		args = append(args, rec.TenantID, rec.ID, rec.Version-1)
		q := fmt.Sprintf(`UPDATE %s SET %s WHERE tenant_id = $%d AND id = $%d AND version = $%d`, tbl, strings.Join(sets, ", "), idx, idx+1, idx+2)
		tag, err := r.pool.Exec(ctx, q, args...)
		return checkRecordWrite(tag, err)
	}

	raw, err := json.Marshal(rec.Data)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE meta_records
		SET org_id = $1, owner_id = $2, data = $3, version = $4, updated_at = $5
		WHERE tenant_id = $6 AND model_name = $7 AND id = $8 AND version = $9
	`, rec.OrgID, rec.OwnerID, raw, rec.Version, rec.UpdatedAt, rec.TenantID, def.Name, rec.ID, rec.Version-1)
	return checkRecordWrite(tag, err)
}

func (r *PgDynamicRepository) GetRecord(ctx context.Context, def domain.ModelDef, tenantID, id string) (*domain.Record, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if def.StorageStrategy == domain.StorageTable {
		cols, fieldScanTypes := physicalSelectColumns(def)
		tbl := physicalTableName(def.Name)
		q := fmt.Sprintf(`SELECT %s FROM %s WHERE tenant_id = $1 AND id = $2`, strings.Join(cols, ", "), tbl)
		row := r.pool.QueryRow(ctx, q, tenantID, id)
		rec, err := scanPhysicalRow(row, def, fieldScanTypes)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			return nil, err
		}
		return &rec, nil
	}

	var rec domain.Record
	var raw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, tenant_id, model_name, org_id, owner_id, data, version, created_at, updated_at
		FROM meta_records
		WHERE tenant_id = $1 AND model_name = $2 AND id = $3
	`, tenantID, def.Name, id).Scan(&rec.ID, &rec.TenantID, &rec.ModelName, &rec.OrgID, &rec.OwnerID, &raw, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	rec.Data = map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &rec.Data)
	}
	return &rec, nil
}

func (r *PgDynamicRepository) DeleteRecord(ctx context.Context, def domain.ModelDef, tenantID, id string, expectedVersion int) error {
	if tenantID == "" {
		tenantID = "default"
	}
	if def.StorageStrategy == domain.StorageTable {
		tbl := physicalTableName(def.Name)
		tag, err := r.pool.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = $1 AND id = $2 AND version = $3`, tbl), tenantID, id, expectedVersion)
		return checkRecordWrite(tag, err)
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM meta_records WHERE tenant_id = $1 AND model_name = $2 AND id = $3 AND version = $4`, tenantID, def.Name, id, expectedVersion)
	return checkRecordWrite(tag, err)
}

func checkRecordWrite(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("the record has changed")
	}
	return nil
}

func recordScopeWhere(clauses []domain.RecordAccessClause, firstArg int) (string, []any) {
	branches := make([]string, 0, len(clauses))
	var args []any
	for _, clause := range clauses {
		var conditions []string
		for _, dimension := range []struct {
			column string
			ids    []string
		}{{"id", clause.IDs}, {"org_id", clause.OrgIDs}, {"owner_id", clause.OwnerIDs}} {
			if dimension.ids != nil {
				conditions = append(conditions, fmt.Sprintf("%s = ANY($%d)", dimension.column, firstArg+len(args)))
				args = append(args, dimension.ids)
			}
		}
		if len(conditions) == 0 {
			return "TRUE", nil
		}
		branches = append(branches, "("+strings.Join(conditions, " AND ")+")")
	}
	if len(branches) == 0 {
		return "FALSE", nil
	}
	return "(" + strings.Join(branches, " OR ") + ")", args
}

func (r *PgDynamicRepository) QueryRecords(ctx context.Context, def domain.ModelDef, q domain.RecordQuery) ([]domain.Record, int64, error) {
	if q.TenantID == "" {
		q.TenantID = "default"
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 20
	}
	offset := (q.Page - 1) * q.PageSize
	isTable := def.StorageStrategy == domain.StorageTable

	fieldMap := make(map[string]domain.FieldDef, len(def.Fields))
	var searchFields []domain.FieldDef
	for _, f := range def.Fields {
		fieldMap[f.Name] = f
		if f.Searchable {
			searchFields = append(searchFields, f)
		}
	}
	if len(searchFields) == 0 {
		for _, f := range def.Fields {
			if f.Type == domain.FieldString || f.Type == domain.FieldText || f.Type == domain.FieldEnum || f.Type == domain.FieldRef {
				searchFields = append(searchFields, f)
			}
		}
	}

	conds := []string{"tenant_id = $1"}
	args := []any{q.TenantID}
	argIdx := 2

	if !isTable {
		conds = append(conds, fmt.Sprintf("model_name = $%d", argIdx))
		args = append(args, def.Name)
		argIdx++
	}

	// The same scope predicate applies to both the count and the paged rows.
	scopeSQL, scopeArgs := recordScopeWhere(q.Access, argIdx)
	conds = append(conds, scopeSQL)
	args = append(args, scopeArgs...)
	argIdx += len(scopeArgs)

	if q.OrgID != "" {
		conds = append(conds, fmt.Sprintf("org_id = $%d", argIdx))
		args = append(args, q.OrgID)
		argIdx++
	}

	if kw := strings.TrimSpace(q.Keyword); kw != "" && len(searchFields) > 0 {
		var orParts []string
		pattern := "%" + kw + "%"
		for _, sf := range searchFields {
			if isTable {
				orParts = append(orParts, fmt.Sprintf("COALESCE(%s::text, '') ILIKE $%d", physicalColName(sf.Name), argIdx))
			} else {
				orParts = append(orParts, fmt.Sprintf("COALESCE(data->>'%s', '') ILIKE $%d", sf.Name, argIdx))
			}
		}
		conds = append(conds, "("+strings.Join(orParts, " OR ")+")")
		args = append(args, pattern)
		argIdx++
	}

	for fk, fv := range q.Filters {
		fv = strings.TrimSpace(fv)
		if fv == "" {
			continue
		}
		f, ok := fieldMap[fk]
		if !ok {
			continue
		}
		if isTable {
			col := physicalColName(f.Name)
			conds = append(conds, fmt.Sprintf("%s::text = $%d", col, argIdx))
		} else {
			conds = append(conds, fmt.Sprintf("data->>'%s' = $%d", f.Name, argIdx))
		}
		args = append(args, fv)
		argIdx++
	}

	whereClause := "WHERE " + strings.Join(conds, " AND ")
	tableOrMeta := "meta_records"
	if isTable {
		tableOrMeta = physicalTableName(def.Name)
	}

	var total int64
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s %s`, tableOrMeta, whereClause), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	orderCol := "created_at"
	if q.SortBy == "updated_at" {
		orderCol = "updated_at"
	} else if f, ok := fieldMap[q.SortBy]; ok && isTable {
		orderCol = physicalColName(f.Name)
	}
	dir := "DESC"
	if !q.SortDesc && q.SortBy != "" {
		dir = "ASC"
	}

	argsWithPage := append(append([]any(nil), args...), q.PageSize, offset)

	if isTable {
		cols, scanTypes := physicalSelectColumns(def)
		sqlStr := fmt.Sprintf(
			`SELECT %s FROM %s %s ORDER BY %s %s, id ASC LIMIT $%d OFFSET $%d`,
			strings.Join(cols, ", "), tableOrMeta, whereClause, orderCol, dir, argIdx, argIdx+1,
		)
		rows, err := r.pool.Query(ctx, sqlStr, argsWithPage...)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		var out []domain.Record
		for rows.Next() {
			rec, err := scanPhysicalRow(rows, def, scanTypes)
			if err != nil {
				return nil, 0, err
			}
			out = append(out, rec)
		}
		return out, total, rows.Err()
	}

	sqlStr := fmt.Sprintf(`
		SELECT id, tenant_id, model_name, org_id, owner_id, data, version, created_at, updated_at
		FROM meta_records %s
		ORDER BY %s %s, id ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, orderCol, dir, argIdx, argIdx+1)
	rows, err := r.pool.Query(ctx, sqlStr, argsWithPage...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.Record
	for rows.Next() {
		var rec domain.Record
		var raw []byte
		if err := rows.Scan(&rec.ID, &rec.TenantID, &rec.ModelName, &rec.OrgID, &rec.OwnerID, &raw, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, 0, err
		}
		rec.Data = map[string]any{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.Data)
		}
		out = append(out, rec)
	}
	return out, total, rows.Err()
}

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func insertPhysicalRow(ctx context.Context, ex execer, tbl string, def domain.ModelDef, rec *domain.Record) error {
	cols := []string{"id", "tenant_id", "org_id", "owner_id", "version", "created_at", "updated_at"}
	phs := []string{"$1", "$2", "$3", "$4", "$5", "$6", "$7"}
	args := []any{rec.ID, rec.TenantID, rec.OrgID, rec.OwnerID, rec.Version, rec.CreatedAt, rec.UpdatedAt}
	idx := 8
	for _, f := range def.Fields {
		if err := domain.ValidateIdent(f.Name); err != nil {
			return err
		}
		cols = append(cols, physicalColName(f.Name))
		phs = append(phs, fmt.Sprintf("$%d", idx))
		args = append(args, typedArg(f, rec.Data[f.Name]))
		idx++
	}
	q := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, tbl, strings.Join(cols, ", "), strings.Join(phs, ", "))
	_, err := ex.Exec(ctx, q, args...)
	return err
}

func physicalSelectColumns(def domain.ModelDef) ([]string, []domain.FieldDef) {
	cols := []string{"id", "tenant_id", "org_id", "owner_id", "version", "created_at", "updated_at"}
	for _, f := range def.Fields {
		cols = append(cols, physicalColName(f.Name))
	}
	return cols, def.Fields
}

func scanPhysicalRow(row pgx.Row, def domain.ModelDef, fields []domain.FieldDef) (domain.Record, error) {
	rec := domain.Record{
		ModelName: def.Name,
		Data:      make(map[string]any, len(fields)),
	}
	dest := []any{&rec.ID, &rec.TenantID, &rec.OrgID, &rec.OwnerID, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt}
	fieldHolders := make([]any, len(fields))
	for i, f := range fields {
		switch f.Type {
		case domain.FieldNumber:
			var v *float64
			fieldHolders[i] = &v
		case domain.FieldBoolean:
			var v *bool
			fieldHolders[i] = &v
		case domain.FieldDateTime:
			var v *time.Time
			fieldHolders[i] = &v
		default:
			var v *string
			fieldHolders[i] = &v
		}
		dest = append(dest, fieldHolders[i])
	}
	if err := row.Scan(dest...); err != nil {
		return rec, err
	}
	for i, f := range fields {
		switch p := fieldHolders[i].(type) {
		case **float64:
			if *p != nil {
				rec.Data[f.Name] = **p
			}
		case **bool:
			if *p != nil {
				rec.Data[f.Name] = **p
			}
		case **time.Time:
			if *p != nil {
				rec.Data[f.Name] = (*p).UTC().Format(time.RFC3339)
			}
		case **string:
			if *p != nil {
				rec.Data[f.Name] = **p
			}
		}
	}
	return rec, nil
}

func typedArg(f domain.FieldDef, val any) any {
	if val == nil {
		return nil
	}
	switch f.Type {
	case domain.FieldDateTime:
		switch v := val.(type) {
		case time.Time:
			return v.UTC()
		default:
			s := strings.TrimSpace(fmt.Sprint(v))
			if s == "" {
				return nil
			}
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.UTC()
			}
			return s
		}
	case domain.FieldNumber, domain.FieldBoolean:
		return val
	default:
		return fmt.Sprint(val)
	}
}
