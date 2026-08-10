package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"iam-backend/internal/domain"
	"iam-backend/internal/infrastructure/security"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func ConnectDB(databaseURL string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	config.MaxConns = 10
	config.MinConns = 1
	config.MaxConnLifetime = time.Hour
	config.HealthCheckPeriod = 30 * time.Second
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, err
	}
	return pool, pool.Ping(context.Background())
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) EnsureAdminUser(ctx context.Context, email, password string) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity."user" WHERE lower(email) = lower($1))`, email).Scan(&exists); err != nil {
		return err
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	if exists {
		_, err := r.db.Exec(ctx, `UPDATE identity."user" SET password_hash=$2, is_active=true, updated_at=now() WHERE lower(email)=lower($1)`, email, hash)
		return err
	}
	var userID string
	if err := r.db.QueryRow(ctx, `INSERT INTO identity."user" (email, password_hash, first_name, last_name, actor_type) VALUES ($1,$2,'System','Admin','USER') RETURNING id`, email, hash).Scan(&userID); err != nil {
		return err
	}
	var roleID string
	if err := r.db.QueryRow(ctx, `SELECT id FROM rbac.role WHERE name = 'SYSTEM_ADMIN'`).Scan(&roleID); err != nil {
		return nil
	}
	_, err = r.db.Exec(ctx, `INSERT INTO rbac.user_role (user_id, role_id, assigned_by) VALUES ($1,$2,$1) ON CONFLICT DO NOTHING`, userID, roleID)
	return err
}

func scanUser(row pgx.Row) (*domain.User, error) {
	u := &domain.User{}
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FirstName, &u.LastName, &u.FullName, &u.ActorType, &u.ActorID, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, userSelect()+` WHERE lower(email) = lower($1)`, email))
}

func (r *Repository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, userSelect()+` WHERE id = $1`, id))
}

func (r *Repository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity."user" WHERE lower(email) = lower($1))`, email).Scan(&exists)
	return exists, err
}

func (r *Repository) CreateUser(ctx context.Context, user *domain.User) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO identity."user" (email,password_hash,first_name,last_name,actor_type,actor_id) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		user.Email, user.PasswordHash, user.FirstName, user.LastName, user.ActorType, user.ActorID).Scan(&id)
	return id, mapPGError(err)
}

func (r *Repository) UpdateUser(ctx context.Context, userID string, req domain.UserUpdateRequest) (*domain.User, error) {
	current, err := r.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if req.FirstName != nil {
		current.FirstName = *req.FirstName
	}
	if req.LastName != nil {
		current.LastName = *req.LastName
	}
	if req.ActorType != nil {
		current.ActorType = *req.ActorType
	}
	if req.ActorID != nil {
		current.ActorID = req.ActorID
	}
	if req.IsActive != nil {
		current.IsActive = *req.IsActive
	}
	_, err = r.db.Exec(ctx, `UPDATE identity."user" SET first_name=$2,last_name=$3,actor_type=$4,actor_id=$5,is_active=$6,updated_at=now() WHERE id=$1`,
		userID, current.FirstName, current.LastName, current.ActorType, current.ActorID, current.IsActive)
	if err != nil {
		return nil, err
	}
	return r.FindByID(ctx, userID)
}

func (r *Repository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	_, err := r.db.Exec(ctx, `UPDATE identity."user" SET password_hash=$2, updated_at=now() WHERE id=$1`, userID, passwordHash)
	return err
}

func (r *Repository) AssignRole(ctx context.Context, userID, roleName, assignedBy string, trainingCenterID *string, expiresAt *time.Time) (*domain.UserRole, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO rbac.user_role (user_id, role_id, assigned_by, training_center_id, expires_at)
SELECT $1, id, $3, $4, $5 FROM rbac.role WHERE name=$2 OR id::text=$2
ON CONFLICT (user_id, role_id, training_center_id) DO UPDATE SET expires_at = EXCLUDED.expires_at
RETURNING id, user_id, role_id, (SELECT name FROM rbac.role WHERE id=role_id), training_center_id, assigned_by, assigned_at, expires_at`,
		userID, roleName, assignedBy, trainingCenterID, expiresAt)
	ur := &domain.UserRole{}
	if err := row.Scan(&ur.ID, &ur.UserID, &ur.RoleID, &ur.RoleName, &ur.TrainingCenterID, &ur.AssignedBy, &ur.AssignedAt, &ur.ExpiresAt); err != nil {
		return nil, mapPGError(err)
	}
	return ur, nil
}

func (r *Repository) RevokeRole(ctx context.Context, userID, roleName string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM rbac.user_role ur USING rbac.role ro WHERE ur.role_id=ro.id AND ur.user_id=$1 AND ro.name=$2`, userID, roleName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) DeactivateUser(ctx context.Context, userID string) error {
	tag, err := r.db.Exec(ctx, `UPDATE identity."user" SET is_active=false, updated_at=now() WHERE id=$1`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) ListUsers(ctx context.Context, limit, offset int, role string, active *bool, trainingCenterID string) ([]domain.User, int, error) {
	filters, args := []string{}, []any{}
	if role != "" {
		args = append(args, role)
		filters = append(filters, fmt.Sprintf(`EXISTS (SELECT 1 FROM rbac.user_role ur JOIN rbac.role ro ON ro.id=ur.role_id WHERE ur.user_id=u.id AND ro.name=$%d)`, len(args)))
	}
	if active != nil {
		args = append(args, *active)
		filters = append(filters, fmt.Sprintf(`u.is_active=$%d`, len(args)))
	}
	if trainingCenterID != "" {
		args = append(args, trainingCenterID)
		filters = append(filters, fmt.Sprintf(`EXISTS (SELECT 1 FROM rbac.user_role ur WHERE ur.user_id=u.id AND ur.training_center_id=$%d)`, len(args)))
	}
	where := ""
	if len(filters) > 0 {
		where = " WHERE " + strings.Join(filters, " AND ")
	}
	countArgs := append([]any{}, args...)
	args = append(args, limit, offset)
	rows, err := r.db.Query(ctx, userSelectWithAlias()+where+fmt.Sprintf(` ORDER BY u.email LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	users := []domain.User{}
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FirstName, &u.LastName, &u.FullName, &u.ActorType, &u.ActorID, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	var total int
	err = r.db.QueryRow(ctx, `SELECT COUNT(1) FROM identity."user" u`+where, countArgs...).Scan(&total)
	return users, total, err
}

func (r *Repository) FindRoleByName(ctx context.Context, name string) (*domain.Role, error) {
	return nil, domain.ErrNotFound
}

func (r *Repository) FindRolesByUserID(ctx context.Context, userID string) ([]domain.Role, error) {
	rows, err := r.db.Query(ctx, `SELECT ro.id, ro.name, ro.display_name, ro.description, ro.is_system_role, ro.created_at FROM rbac.role ro JOIN rbac.user_role ur ON ur.role_id=ro.id WHERE ur.user_id=$1 AND (ur.expires_at IS NULL OR ur.expires_at > now()) ORDER BY ro.display_name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Role{}
	for rows.Next() {
		var v domain.Role
		if err := rows.Scan(&v.ID, &v.Name, &v.DisplayName, &v.Description, &v.IsSystemRole, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) FindAssignedRolesByUserID(ctx context.Context, userID string) ([]domain.AssignedRole, error) {
	rows, err := r.db.Query(ctx, `SELECT ur.id, ro.name, ur.training_center_id, ur.expires_at FROM rbac.user_role ur JOIN rbac.role ro ON ro.id=ur.role_id WHERE ur.user_id=$1 ORDER BY ro.display_name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AssignedRole{}
	for rows.Next() {
		var v domain.AssignedRole
		if err := rows.Scan(&v.ID, &v.Name, &v.TrainingCenterID, &v.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) FindFeatureCodesByUserID(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT f.code FROM rbac_catalog.feature f JOIN rbac.role_feature rf ON rf.feature_id=f.id JOIN rbac.user_role ur ON ur.role_id=rf.role_id WHERE ur.user_id=$1 AND f.is_active AND (ur.expires_at IS NULL OR ur.expires_at > now())
UNION SELECT DISTINCT f.code FROM rbac.user_scope_override uso JOIN rbac_catalog.feature f ON f.id=uso.feature_id WHERE uso.user_id=$1 AND uso.is_allowed AND (uso.expires_at IS NULL OR uso.expires_at > now()) ORDER BY 1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStrings(rows)
}

func (r *Repository) FindModuleCodesByUserID(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT m.code FROM rbac_catalog.module m JOIN rbac_catalog.feature f ON f.module_id=m.id JOIN rbac.role_feature rf ON rf.feature_id=f.id JOIN rbac.user_role ur ON ur.role_id=rf.role_id WHERE ur.user_id=$1 AND m.is_active AND f.is_active ORDER BY m.code`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStrings(rows)
}

func (r *Repository) ListRoles(ctx context.Context) ([]domain.Role, error) {
	rows, err := r.db.Query(ctx, `SELECT id,name,display_name,description,is_system_role,created_at FROM rbac.role ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Role{}
	for rows.Next() {
		var v domain.Role
		if err := rows.Scan(&v.ID, &v.Name, &v.DisplayName, &v.Description, &v.IsSystemRole, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) ListRoleFeatures(ctx context.Context, roleID string) ([]domain.RoleFeature, error) {
	rows, err := r.db.Query(ctx, `SELECT f.code, f.name, f.action_level, rf.scope_type FROM rbac.role_feature rf JOIN rbac_catalog.feature f ON f.id=rf.feature_id WHERE rf.role_id=$1 ORDER BY f.code`, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RoleFeature{}
	for rows.Next() {
		var v domain.RoleFeature
		if err := rows.Scan(&v.FeatureCode, &v.FeatureName, &v.ActionLevel, &v.ScopeType); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) ListModules(ctx context.Context) ([]domain.Module, error) {
	rows, err := r.db.Query(ctx, `SELECT id, code, name, description, display_order, icon_key FROM rbac_catalog.module WHERE is_active ORDER BY display_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	modules := []domain.Module{}
	for rows.Next() {
		var m domain.Module
		if err := rows.Scan(&m.ID, &m.Code, &m.Name, &m.Description, &m.DisplayOrder, &m.IconKey); err != nil {
			return nil, err
		}
		modules = append(modules, m)
	}
	for i := range modules {
		frows, err := r.db.Query(ctx, `SELECT id, code, name, action_level FROM rbac_catalog.feature WHERE module_id=$1 AND is_active ORDER BY code`, modules[i].ID)
		if err != nil {
			return nil, err
		}
		for frows.Next() {
			var f domain.FeatureBrief
			if err := frows.Scan(&f.ID, &f.Code, &f.Name, &f.ActionLevel); err != nil {
				frows.Close()
				return nil, err
			}
			modules[i].Features = append(modules[i].Features, f)
		}
		frows.Close()
	}
	return modules, rows.Err()
}

func (r *Repository) SaveRefreshToken(ctx context.Context, userID, tokenHash, deviceHint, ipAddress string, expiresAt time.Time) error {
	_, err := r.db.Exec(ctx, `INSERT INTO session.refresh_token (user_id,token_hash,device_hint,ip_address,expires_at) VALUES ($1,$2,$3,$4,$5)`, userID, tokenHash, nullString(deviceHint), nullString(ipAddress), expiresAt)
	return err
}

func (r *Repository) FindRefreshToken(ctx context.Context, tokenHash string) (*domain.RefreshToken, error) {
	t := &domain.RefreshToken{}
	err := r.db.QueryRow(ctx, `SELECT id,user_id,device_hint,ip_address,expires_at,is_revoked,revoked_at,created_at FROM session.refresh_token WHERE token_hash=$1`, tokenHash).Scan(&t.ID, &t.UserID, &t.DeviceHint, &t.IPAddress, &t.ExpiresAt, &t.IsRevoked, &t.RevokedAt, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return t, err
}

func (r *Repository) RevokeTokens(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, `UPDATE session.refresh_token SET is_revoked=true, revoked_at=now() WHERE user_id=$1 AND NOT is_revoked`, userID)
	return err
}
func (r *Repository) ListUserSessions(ctx context.Context, userID string) ([]domain.RefreshToken, error) {
	rows, err := r.db.Query(ctx, `SELECT id,user_id,device_hint,ip_address,expires_at,is_revoked,revoked_at,created_at FROM session.refresh_token WHERE user_id=$1 AND expires_at > now() ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RefreshToken{}
	for rows.Next() {
		var t domain.RefreshToken
		if err := rows.Scan(&t.ID, &t.UserID, &t.DeviceHint, &t.IPAddress, &t.ExpiresAt, &t.IsRevoked, &t.RevokedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (r *Repository) RevokeSession(ctx context.Context, userID, sessionID string) error {
	tag, err := r.db.Exec(ctx, `UPDATE session.refresh_token SET is_revoked=true, revoked_at=now() WHERE user_id=$1 AND id=$2`, userID, sessionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) SavePasswordResetRequest(ctx context.Context, userID, tokenHash string, expiresAt time.Time, ipAddress string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO session.password_reset_request (user_id,token_hash,expires_at,ip_address) VALUES ($1,$2,$3,$4)`, userID, tokenHash, expiresAt, nullString(ipAddress))
	return err
}
func (r *Repository) FindPasswordResetRequestByTokenHash(ctx context.Context, tokenHash string) (*domain.PasswordResetRequestEntity, error) {
	e := &domain.PasswordResetRequestEntity{}
	err := r.db.QueryRow(ctx, `SELECT user_id, expires_at, is_used FROM session.password_reset_request WHERE token_hash=$1`, tokenHash).Scan(&e.UserID, &e.ExpiresAt, &e.IsUsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return e, err
}
func (r *Repository) MarkPasswordResetUsed(ctx context.Context, tokenHash string) error {
	_, err := r.db.Exec(ctx, `UPDATE session.password_reset_request SET is_used=true WHERE token_hash=$1`, tokenHash)
	return err
}

func (r *Repository) ListScopeOverrides(ctx context.Context, userID string) ([]domain.ScopeOverride, error) {
	rows, err := r.db.Query(ctx, `SELECT uso.id,f.code,uso.scope_type,uso.is_allowed,uso.reason,uso.granted_by,uso.expires_at,uso.created_at FROM rbac.user_scope_override uso JOIN rbac_catalog.feature f ON f.id=uso.feature_id WHERE uso.user_id=$1 ORDER BY uso.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ScopeOverride{}
	for rows.Next() {
		var v domain.ScopeOverride
		if err := rows.Scan(&v.ID, &v.FeatureCode, &v.ScopeType, &v.IsAllowed, &v.Reason, &v.GrantedBy, &v.ExpiresAt, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) CreateScopeOverride(ctx context.Context, userID string, req domain.ScopeOverrideCreate, grantedBy string) (*domain.ScopeOverride, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO rbac.user_scope_override (user_id,feature_id,scope_type,is_allowed,reason,granted_by,expires_at) SELECT $1,id,$3,$4,$5,$6,$7 FROM rbac_catalog.feature WHERE code=$2 RETURNING id`, userID, req.FeatureCode, req.ScopeType, req.IsAllowed, req.Reason, grantedBy, req.ExpiresAt)
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, mapPGError(err)
	}
	list, err := r.ListScopeOverrides(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *Repository) RevokeScopeOverride(ctx context.Context, userID, overrideID string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM rbac.user_scope_override WHERE user_id=$1 AND id=$2`, userID, overrideID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) SaveLoginAudit(ctx context.Context, userID *string, email, outcome, ipAddress, userAgent string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO identity_audit.audit_login (user_id,email_attempted,outcome,ip_address,user_agent) VALUES ($1,$2,$3,$4,$5)`, userID, email, outcome, nullString(ipAddress), nullString(userAgent))
	return err
}
func (r *Repository) ListLoginAudit(ctx context.Context, limit int, cursor, userID, email, outcome, from, to string) ([]domain.LoginAuditEntry, string, error) {
	filters, args := []string{}, []any{}
	if cursor != "" {
		args = append(args, cursor)
		filters = append(filters, fmt.Sprintf(`attempted_at < $%d::timestamptz`, len(args)))
	}
	if userID != "" {
		args = append(args, userID)
		filters = append(filters, fmt.Sprintf(`user_id = $%d`, len(args)))
	}
	if email != "" {
		args = append(args, email)
		filters = append(filters, fmt.Sprintf(`email_attempted = $%d`, len(args)))
	}
	if outcome != "" {
		args = append(args, outcome)
		filters = append(filters, fmt.Sprintf(`outcome = $%d`, len(args)))
	}
	if from != "" {
		args = append(args, from)
		filters = append(filters, fmt.Sprintf(`attempted_at >= $%d::timestamptz`, len(args)))
	}
	if to != "" {
		args = append(args, to)
		filters = append(filters, fmt.Sprintf(`attempted_at < $%d::timestamptz`, len(args)))
	}
	where := ""
	if len(filters) > 0 {
		where = " WHERE " + strings.Join(filters, " AND ")
	}
	args = append(args, limit+1)
	rows, err := r.db.Query(ctx, `SELECT id,user_id,email_attempted,outcome,ip_address,user_agent,attempted_at FROM identity_audit.audit_login`+where+fmt.Sprintf(` ORDER BY attempted_at DESC LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []domain.LoginAuditEntry{}
	for rows.Next() {
		var v domain.LoginAuditEntry
		if err := rows.Scan(&v.ID, &v.UserID, &v.EmailAttempted, &v.Outcome, &v.IPAddress, &v.UserAgent, &v.AttemptedAt); err != nil {
			return nil, "", err
		}
		out = append(out, v)
	}
	next := ""
	if len(out) > limit {
		next = out[limit-1].AttemptedAt.Format(time.RFC3339Nano)
		out = out[:limit]
	}
	return out, next, rows.Err()
}

func userSelect() string {
	return `SELECT id,email,password_hash,first_name,last_name,trim(first_name || ' ' || last_name),actor_type,actor_id,is_active,last_login_at,created_at,updated_at FROM identity."user"`
}
func userSelectWithAlias() string {
	return `SELECT u.id,u.email,u.password_hash,u.first_name,u.last_name,trim(u.first_name || ' ' || u.last_name),u.actor_type,u.actor_id,u.is_active,u.last_login_at,u.created_at,u.updated_at FROM identity."user" u`
}
func nullString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
func scanStrings(rows pgx.Rows) ([]string, error) {
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func mapPGError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errors.New("duplicate")
	}
	return err
}
