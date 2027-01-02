/*
   telax-manager
   internal/infrastructure/persistence/postgres_repo.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shezw/telax-manager/internal/domain/studio"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

// PostgresRepository implements hub.Repository backed by a PostgreSQL connection pool (pgx/v5, zero CGO).
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// ConnectPostgres opens a pgxpool connection, applies the embedded schema DDL, and seeds default studio accounts.
func ConnectPostgres(ctx context.Context, dsn string) (*PostgresRepository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, "connect postgresql pool", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errs.Wrap(errs.CodeInternal, "ping postgresql", err)
	}
	if _, err := pool.Exec(ctx, PostgresSchemaSQL); err != nil {
		pool.Close()
		return nil, errs.Wrap(errs.CodeInternal, "apply postgresql schema migration", err)
	}
	repo := &PostgresRepository{pool: pool}
	_ = repo.seedDefaults(ctx)
	return repo, nil
}

// Close releases all pooled PostgreSQL connections.
func (r *PostgresRepository) Close() {
	if r.pool != nil {
		r.pool.Close()
	}
}

func (r *PostgresRepository) seedDefaults(ctx context.Context) error {
	defaultHash, _ := auth.HashPassword("telax123")
	users := []struct {
		id, usr, name, role string
		roles               []string
	}{
		{"usr_admin", "admin", "Studio 总管理员", "admin", []string{"admin"}},
		{"usr_director", "director", "执行导演 (兼算力调度)", "director", []string{"director", "node_ops"}},
		{"usr_artist", "artist", "AIGC 视效制作师", "artist", []string{"artist"}},
		{"usr_reviewer", "reviewer", "审片质检员", "reviewer", []string{"reviewer"}},
		{"usr_viewer", "viewer", "外部审阅访客", "viewer", []string{"viewer"}},
	}
	for _, u := range users {
		_, _ = r.pool.Exec(ctx, `
			INSERT INTO users (id, username, display_name, passcode_hash, global_role, roles)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (id) DO NOTHING`,
			u.id, u.usr, u.name, defaultHash, u.role, u.roles,
		)
	}
	_, _ = r.pool.Exec(ctx, `
		INSERT INTO projects (id, slug, name, owner_id)
		VALUES ('proj_default', 'main-episode', '主项目 · 第一季视效成片', 'usr_admin')
		ON CONFLICT (id) DO NOTHING`)
	polRaw, _ := json.Marshal(DefaultStudioAuthPolicy())
	_, _ = r.pool.Exec(ctx, `
		INSERT INTO auth_policies (id, policy_json) VALUES ('default', $1::jsonb)
		ON CONFLICT (id) DO NOTHING`, string(polRaw))
	return nil
}

func scanUserRow(row pgx.Row) (protocol.UserRecord, error) {
	var u protocol.UserRecord
	var role string
	var rolesRaw []string
	err := row.Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.PasscodeHash, &role,
		&rolesRaw, &u.CustomActions, &u.DeniedActions, &u.Disabled, &u.LastLoginAt, &u.CreatedAt,
	)
	if err != nil {
		return protocol.UserRecord{}, err
	}
	u.GlobalRole = protocol.StudioRole(role)
	for _, rs := range rolesRaw {
		u.Roles = append(u.Roles, protocol.StudioRole(rs))
	}
	u.Roles = u.EffectiveRoles()
	u.GlobalRole = u.Roles[0]
	return u, nil
}

func (r *PostgresRepository) GetUserByID(ctx context.Context, userID string) (protocol.UserRecord, bool, error) {
	u, err := scanUserRow(r.pool.QueryRow(ctx, `
		SELECT id, username, display_name, passcode_hash, global_role, roles, custom_actions, denied_actions, disabled, last_login_at, created_at
		FROM users WHERE id = $1`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.UserRecord{}, false, nil
	}
	if err != nil {
		return protocol.UserRecord{}, false, errs.Wrap(errs.CodeInternal, "query user by id", err)
	}
	return u, true, nil
}

func (r *PostgresRepository) GetUserByUsername(ctx context.Context, username string) (protocol.UserRecord, bool, error) {
	target := strings.ToLower(strings.TrimSpace(username))
	if target == "owner" {
		target = "admin"
	} else if target == "guest" {
		target = "viewer"
	}
	u, err := scanUserRow(r.pool.QueryRow(ctx, `
		SELECT id, username, display_name, passcode_hash, global_role, roles, custom_actions, denied_actions, disabled, last_login_at, created_at
		FROM users WHERE LOWER(username) = $1`, target))
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.UserRecord{}, false, nil
	}
	if err != nil {
		return protocol.UserRecord{}, false, errs.Wrap(errs.CodeInternal, "query user", err)
	}
	return u, true, nil
}

func (r *PostgresRepository) SaveUser(ctx context.Context, u protocol.UserRecord) error {
	u.Roles = u.EffectiveRoles()
	u.GlobalRole = u.Roles[0]
	rolesStr := make([]string, len(u.Roles))
	for i, rl := range u.Roles {
		rolesStr[i] = string(rl)
	}
	if u.CustomActions == nil {
		u.CustomActions = []string{}
	}
	if u.DeniedActions == nil {
		u.DeniedActions = []string{}
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO users (id, username, display_name, passcode_hash, global_role, roles, custom_actions, denied_actions, disabled, last_login_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (id) DO UPDATE SET
			username = EXCLUDED.username,
			display_name = EXCLUDED.display_name,
			passcode_hash = CASE WHEN EXCLUDED.passcode_hash = '' THEN users.passcode_hash ELSE EXCLUDED.passcode_hash END,
			global_role = EXCLUDED.global_role,
			roles = EXCLUDED.roles,
			custom_actions = EXCLUDED.custom_actions,
			denied_actions = EXCLUDED.denied_actions,
			disabled = EXCLUDED.disabled,
			last_login_at = COALESCE(EXCLUDED.last_login_at, users.last_login_at)`,
		u.ID, u.Username, u.DisplayName, u.PasscodeHash, string(u.GlobalRole), rolesStr, u.CustomActions, u.DeniedActions, u.Disabled, u.LastLoginAt, u.CreatedAt,
	)
	if err != nil {
		return errs.Wrap(errs.CodeConflict, "save user failed (duplicate username or constraint)", err)
	}
	_, _ = r.pool.Exec(ctx, `
		INSERT INTO project_members (project_id, user_id, role)
		VALUES ('proj_default', $1, $2) ON CONFLICT DO NOTHING`, u.ID, string(u.GlobalRole))
	return nil
}

func (r *PostgresRepository) DeleteUser(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	return err
}

func (r *PostgresRepository) ListUsers(ctx context.Context) ([]protocol.UserRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, username, display_name, passcode_hash, global_role, roles, custom_actions, denied_actions, disabled, last_login_at, created_at
		FROM users ORDER BY username`)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, "list users", err)
	}
	defer rows.Close()
	var out []protocol.UserRecord
	for rows.Next() {
		u, err := scanUserRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *PostgresRepository) GetAuthPolicy(ctx context.Context) (protocol.AuthPolicy, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT policy_json FROM auth_policies WHERE id = 'default'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) || len(raw) == 0 {
		return DefaultStudioAuthPolicy(), nil
	}
	if err != nil {
		return DefaultStudioAuthPolicy(), err
	}
	var p protocol.AuthPolicy
	if json.Unmarshal(raw, &p) != nil || p.SessionTTLDays <= 0 {
		return DefaultStudioAuthPolicy(), nil
	}
	return p, nil
}

func (r *PostgresRepository) SaveAuthPolicy(ctx context.Context, p protocol.AuthPolicy) error {
	raw, _ := json.Marshal(p)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_policies (id, policy_json, updated_at)
		VALUES ('default', $1::jsonb, NOW())
		ON CONFLICT (id) DO UPDATE SET policy_json = EXCLUDED.policy_json, updated_at = NOW()`, string(raw))
	return err
}

func (r *PostgresRepository) SaveSession(ctx context.Context, s protocol.UserSessionRecord) error {
	roles := make([]string, len(s.RolesSnapshot))
	for i, rl := range s.RolesSnapshot {
		roles[i] = string(rl)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_sessions (session_id, user_id, username, device_name, roles_snapshot, issued_at, last_renewed_at, expires_at, revoked)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (session_id) DO UPDATE SET
			roles_snapshot = EXCLUDED.roles_snapshot,
			last_renewed_at = EXCLUDED.last_renewed_at,
			expires_at = EXCLUDED.expires_at,
			revoked = EXCLUDED.revoked`,
		s.SessionID, s.UserID, s.Username, s.DeviceName, roles, s.IssuedAt, s.LastRenewedAt, s.ExpiresAt, s.Revoked,
	)
	return err
}

func (r *PostgresRepository) GetSession(ctx context.Context, sessionID string) (protocol.UserSessionRecord, bool, error) {
	var s protocol.UserSessionRecord
	var roles []string
	err := r.pool.QueryRow(ctx, `
		SELECT session_id, user_id, username, device_name, roles_snapshot, issued_at, last_renewed_at, expires_at, revoked
		FROM user_sessions WHERE session_id = $1`, sessionID,
	).Scan(&s.SessionID, &s.UserID, &s.Username, &s.DeviceName, &roles, &s.IssuedAt, &s.LastRenewedAt, &s.ExpiresAt, &s.Revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.UserSessionRecord{}, false, nil
	}
	if err != nil {
		return protocol.UserSessionRecord{}, false, err
	}
	for _, rl := range roles {
		s.RolesSnapshot = append(s.RolesSnapshot, protocol.StudioRole(rl))
	}
	return s, true, nil
}

func (r *PostgresRepository) ListSessions(ctx context.Context) ([]protocol.UserSessionRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT session_id, user_id, username, device_name, roles_snapshot, issued_at, last_renewed_at, expires_at, revoked
		FROM user_sessions ORDER BY last_renewed_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.UserSessionRecord
	for rows.Next() {
		var s protocol.UserSessionRecord
		var roles []string
		if err := rows.Scan(&s.SessionID, &s.UserID, &s.Username, &s.DeviceName, &roles, &s.IssuedAt, &s.LastRenewedAt, &s.ExpiresAt, &s.Revoked); err != nil {
			return nil, err
		}
		for _, rl := range roles {
			s.RolesSnapshot = append(s.RolesSnapshot, protocol.StudioRole(rl))
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *PostgresRepository) UpsertPublicResource(ctx context.Context, res protocol.PublicResourceRecord) error {
	permsRaw, _ := json.Marshal(res.UserPermissions)
	filesRaw, _ := json.Marshal(res.Files)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO public_resources (id, node_id, node_name, node_online, p2p_endpoint, dir_id, name, description, category, node_path, node_max_perm, default_user_perm, user_permissions_json, file_count, total_bytes, files_json, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14,$15,$16::jsonb,$17)
		ON CONFLICT (id) DO UPDATE SET
			node_name = EXCLUDED.node_name,
			node_online = EXCLUDED.node_online,
			p2p_endpoint = EXCLUDED.p2p_endpoint,
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			category = EXCLUDED.category,
			node_path = EXCLUDED.node_path,
			node_max_perm = EXCLUDED.node_max_perm,
			default_user_perm = EXCLUDED.default_user_perm,
			user_permissions_json = EXCLUDED.user_permissions_json,
			file_count = EXCLUDED.file_count,
			total_bytes = EXCLUDED.total_bytes,
			files_json = EXCLUDED.files_json,
			updated_at = EXCLUDED.updated_at`,
		res.ID, res.NodeID, res.NodeName, res.NodeOnline, res.P2PEndpoint, res.DirID, res.Name, res.Description, res.Category, res.NodePath,
		string(res.NodeMaxPerm), string(res.DefaultUserPerm), string(permsRaw), res.FileCount, res.TotalBytes, string(filesRaw), res.UpdatedAt,
	)
	return err
}

func scanPublicResource(row pgx.Row) (protocol.PublicResourceRecord, error) {
	var res protocol.PublicResourceRecord
	var maxP, defP string
	var permsRaw, filesRaw []byte
	err := row.Scan(
		&res.ID, &res.NodeID, &res.NodeName, &res.NodeOnline, &res.P2PEndpoint, &res.DirID,
		&res.Name, &res.Description, &res.Category, &res.NodePath, &maxP, &defP,
		&permsRaw, &res.FileCount, &res.TotalBytes, &filesRaw, &res.UpdatedAt,
	)
	if err != nil {
		return protocol.PublicResourceRecord{}, err
	}
	res.NodeMaxPerm = protocol.ResourcePerm(maxP)
	res.DefaultUserPerm = protocol.ResourcePerm(defP)
	_ = json.Unmarshal(permsRaw, &res.UserPermissions)
	if res.UserPermissions == nil {
		res.UserPermissions = make(map[string]protocol.ResourcePerm)
	}
	_ = json.Unmarshal(filesRaw, &res.Files)
	return res, nil
}

func (r *PostgresRepository) GetPublicResource(ctx context.Context, resourceID string) (protocol.PublicResourceRecord, bool, error) {
	res, err := scanPublicResource(r.pool.QueryRow(ctx, `
		SELECT id, node_id, node_name, node_online, p2p_endpoint, dir_id, name, description, category, node_path, node_max_perm, default_user_perm, user_permissions_json, file_count, total_bytes, files_json, updated_at
		FROM public_resources WHERE id = $1`, resourceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.PublicResourceRecord{}, false, nil
	}
	if err != nil {
		return protocol.PublicResourceRecord{}, false, err
	}
	return res, true, nil
}

func (r *PostgresRepository) ListPublicResources(ctx context.Context) ([]protocol.PublicResourceRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, node_id, node_name, node_online, p2p_endpoint, dir_id, name, description, category, node_path, node_max_perm, default_user_perm, user_permissions_json, file_count, total_bytes, files_json, updated_at
		FROM public_resources ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.PublicResourceRecord
	for rows.Next() {
		res, err := scanPublicResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, nil
}

func (r *PostgresRepository) DeletePublicResource(ctx context.Context, resourceID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM public_resources WHERE id = $1`, resourceID)
	return err
}

func (r *PostgresRepository) SaveProject(ctx context.Context, p protocol.ProjectRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO projects (id, slug, name, owner_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`,
		p.ID, p.Slug, p.Name, p.OwnerID, p.CreatedAt,
	)
	if err != nil {
		return errs.Wrap(errs.CodeInternal, "save project", err)
	}
	_, _ = r.pool.Exec(ctx, `
		INSERT INTO project_members (project_id, user_id, role)
		VALUES ($1, $2, 'admin') ON CONFLICT DO NOTHING`, p.ID, p.OwnerID)
	return nil
}

func (r *PostgresRepository) ListProjectsForUser(ctx context.Context, userID string, viewAll bool) ([]protocol.ProjectRecord, error) {
	q := `SELECT id, slug, name, owner_id, created_at FROM projects ORDER BY id`
	var rows pgx.Rows
	var err error
	if viewAll {
		rows, err = r.pool.Query(ctx, q)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT DISTINCT p.id, p.slug, p.name, p.owner_id, p.created_at
			FROM projects p
			LEFT JOIN project_members m ON m.project_id = p.id
			WHERE p.owner_id = $1 OR m.user_id = $1
			ORDER BY p.id`, userID)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, "list projects", err)
	}
	defer rows.Close()
	var out []protocol.ProjectRecord
	for rows.Next() {
		var p protocol.ProjectRecord
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.OwnerID, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *PostgresRepository) SaveInvite(ctx context.Context, inv studio.InviteSession) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO pairing_tokens (id, pin_code, role, cert_thumbprint, max_uses, used_count, failed_attempts, max_failures, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		inv.ID, inv.PIN, string(inv.Role), inv.CertThumbprint, inv.MaxUses, inv.UsedCount, inv.FailedAttempts, inv.MaxFailures, inv.ExpiresAt, inv.CreatedAt,
	)
	return err
}

func (r *PostgresRepository) ListActiveInvites(ctx context.Context, now time.Time) ([]studio.InviteSession, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, pin_code, role, cert_thumbprint, max_uses, used_count, failed_attempts, max_failures, expires_at, created_at
		FROM pairing_tokens WHERE expires_at > $1 AND used_count < max_uses`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []studio.InviteSession
	for rows.Next() {
		var s studio.InviteSession
		var role string
		if err := rows.Scan(&s.ID, &s.PIN, &role, &s.CertThumbprint, &s.MaxUses, &s.UsedCount, &s.FailedAttempts, &s.MaxFailures, &s.ExpiresAt, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.Role = platform.ComponentRole(role)
		out = append(out, s)
	}
	return out, nil
}

func (r *PostgresRepository) UpdateInvite(ctx context.Context, inv studio.InviteSession) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE pairing_tokens SET used_count = $2, failed_attempts = $3 WHERE id = $1`,
		inv.ID, inv.UsedCount, inv.FailedAttempts)
	return err
}

func (r *PostgresRepository) UpsertNode(ctx context.Context, n studio.ComputeNode) error {
	gpusRaw, _ := json.Marshal(n.GPUs)
	metricsRaw, _ := json.Marshal(n.Metrics)
	dirsRaw, _ := json.Marshal(n.ResourceDirs)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO nodes (id, name, os, arch, p2p_endpoint, install_dir, download_dir, seeding_enabled, seeding_quota_gb, capabilities, installed_packs, gpus_json, metrics_json, resource_dirs_json, active_jobs, online, last_seen_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13::jsonb,$14::jsonb,$15,$16,$17)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			p2p_endpoint = EXCLUDED.p2p_endpoint,
			install_dir = EXCLUDED.install_dir,
			download_dir = EXCLUDED.download_dir,
			seeding_enabled = EXCLUDED.seeding_enabled,
			seeding_quota_gb = EXCLUDED.seeding_quota_gb,
			capabilities = EXCLUDED.capabilities,
			installed_packs = EXCLUDED.installed_packs,
			gpus_json = EXCLUDED.gpus_json,
			metrics_json = EXCLUDED.metrics_json,
			resource_dirs_json = EXCLUDED.resource_dirs_json,
			active_jobs = EXCLUDED.active_jobs,
			online = EXCLUDED.online,
			last_seen_at = EXCLUDED.last_seen_at`,
		n.ID, n.Name, n.OS, n.Arch, n.P2PEndpoint, n.InstallDir, n.DownloadDir, n.SeedingEnabled, n.SeedingQuotaGB, n.Capabilities, n.InstalledPacks,
		string(gpusRaw), string(metricsRaw), string(dirsRaw), n.ActiveJobs, n.Online, n.LastSeenAt,
	)
	return err
}

func (r *PostgresRepository) ListNodes(ctx context.Context) ([]studio.ComputeNode, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, os, arch, p2p_endpoint, install_dir, download_dir, seeding_enabled, seeding_quota_gb, capabilities, installed_packs, gpus_json, metrics_json, resource_dirs_json, active_jobs, online, last_seen_at
		FROM nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []studio.ComputeNode
	for rows.Next() {
		var n studio.ComputeNode
		var gpusRaw, metricsRaw, dirsRaw []byte
		if err := rows.Scan(&n.ID, &n.Name, &n.OS, &n.Arch, &n.P2PEndpoint, &n.InstallDir, &n.DownloadDir, &n.SeedingEnabled, &n.SeedingQuotaGB, &n.Capabilities, &n.InstalledPacks, &gpusRaw, &metricsRaw, &dirsRaw, &n.ActiveJobs, &n.Online, &n.LastSeenAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(gpusRaw, &n.GPUs)
		_ = json.Unmarshal(metricsRaw, &n.Metrics)
		_ = json.Unmarshal(dirsRaw, &n.ResourceDirs)
		out = append(out, n)
	}
	return out, nil
}

func (r *PostgresRepository) GetNode(ctx context.Context, nodeID string) (studio.ComputeNode, bool, error) {
	var n studio.ComputeNode
	var gpusRaw, metricsRaw, dirsRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, os, arch, p2p_endpoint, install_dir, download_dir, seeding_enabled, seeding_quota_gb, capabilities, installed_packs, gpus_json, metrics_json, resource_dirs_json, active_jobs, online, last_seen_at
		FROM nodes WHERE id = $1`, nodeID,
	).Scan(&n.ID, &n.Name, &n.OS, &n.Arch, &n.P2PEndpoint, &n.InstallDir, &n.DownloadDir, &n.SeedingEnabled, &n.SeedingQuotaGB, &n.Capabilities, &n.InstalledPacks, &gpusRaw, &metricsRaw, &dirsRaw, &n.ActiveJobs, &n.Online, &n.LastSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return studio.ComputeNode{}, false, nil
	}
	if err != nil {
		return studio.ComputeNode{}, false, err
	}
	_ = json.Unmarshal(gpusRaw, &n.GPUs)
	_ = json.Unmarshal(metricsRaw, &n.Metrics)
	_ = json.Unmarshal(dirsRaw, &n.ResourceDirs)
	return n, true, nil
}

func (r *PostgresRepository) UpsertBlobLocation(ctx context.Context, req protocol.BlobAnnounceRequest, now time.Time) error {
	chunksRaw, _ := json.Marshal(req.Manifest.Chunks)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO blobs (blob_sha256, logical_name, kind, total_bytes, chunk_size, chunks_json)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (blob_sha256) DO NOTHING`,
		req.Manifest.BlobSHA256, req.LogicalName, req.Kind, req.Manifest.TotalBytes, req.Manifest.ChunkSize, string(chunksRaw),
	)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO blob_locations (blob_sha256, node_id, p2p_endpoint, verified_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (blob_sha256, node_id) DO UPDATE SET p2p_endpoint = EXCLUDED.p2p_endpoint, verified_at = EXCLUDED.verified_at`,
		req.Manifest.BlobSHA256, req.NodeID, req.P2PEndpoint, now,
	)
	return err
}

func (r *PostgresRepository) GetTrackedBlob(ctx context.Context, sha256Hex string) (studio.TrackedBlob, bool, error) {
	var tb studio.TrackedBlob
	tb.Manifest.BlobSHA256 = sha256Hex
	var chunksRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT logical_name, kind, total_bytes, chunk_size, chunks_json FROM blobs WHERE blob_sha256 = $1`, sha256Hex,
	).Scan(&tb.LogicalName, &tb.Kind, &tb.Manifest.TotalBytes, &tb.Manifest.ChunkSize, &chunksRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return studio.TrackedBlob{}, false, nil
	}
	if err != nil {
		return studio.TrackedBlob{}, false, err
	}
	_ = json.Unmarshal(chunksRaw, &tb.Manifest.Chunks)
	tb.Locations = make(map[string]studio.BlobLocation)
	rows, err := r.pool.Query(ctx, `SELECT node_id, p2p_endpoint, verified_at FROM blob_locations WHERE blob_sha256 = $1`, sha256Hex)
	if err != nil {
		return tb, true, nil
	}
	defer rows.Close()
	for rows.Next() {
		var loc studio.BlobLocation
		if rows.Scan(&loc.NodeID, &loc.P2PEndpoint, &loc.VerifiedAt) == nil {
			tb.Locations[loc.NodeID] = loc
		}
	}
	return tb, true, nil
}

func (r *PostgresRepository) SaveAsset(ctx context.Context, a protocol.AssetRecord) error {
	metaRaw, _ := json.Marshal(a.Meta)
	paramsRaw, _ := json.Marshal(a.Params)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO assets (id, project_id, name, creator_id, executed_node_id, scene, favorite, blob_sha256, thumb_sha256, scrub_sha256, media_meta_json, params_json, command, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12::jsonb,$13,$14)
		ON CONFLICT (id) DO UPDATE SET favorite = EXCLUDED.favorite`,
		a.ID, a.ProjectID, a.Name, a.CreatorID, a.ExecutedNodeID, a.Scene, a.Favorite, a.BlobSHA256, a.ThumbSHA256, a.ScrubSHA256, string(metaRaw), string(paramsRaw), a.Command, a.CreatedAt,
	)
	return err
}

func (r *PostgresRepository) ListAssets(ctx context.Context, projectID string) ([]protocol.AssetRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, project_id, name, creator_id, executed_node_id, scene, favorite, blob_sha256, thumb_sha256, scrub_sha256, media_meta_json, params_json, command, created_at
		FROM assets WHERE ($1 = '' OR project_id = $1) ORDER BY created_at DESC LIMIT 2000`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.AssetRecord
	for rows.Next() {
		var a protocol.AssetRecord
		var metaRaw, paramsRaw []byte
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Name, &a.CreatorID, &a.ExecutedNodeID, &a.Scene, &a.Favorite, &a.BlobSHA256, &a.ThumbSHA256, &a.ScrubSHA256, &metaRaw, &paramsRaw, &a.Command, &a.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaRaw, &a.Meta)
		_ = json.Unmarshal(paramsRaw, &a.Params)
		out = append(out, a)
	}
	return out, nil
}

func (r *PostgresRepository) ToggleAssetFavorite(ctx context.Context, assetID string, fav bool) error {
	_, err := r.pool.Exec(ctx, `UPDATE assets SET favorite = $2 WHERE id = $1`, assetID, fav)
	return err
}

func (r *PostgresRepository) SaveJob(ctx context.Context, j protocol.JobRecord) error {
	paramsRaw, _ := json.Marshal(j.ParametersJSON)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO jobs (id, project_id, batch_id, submitter_id, scene, required_caps, min_vram_mb, pinned_node_id, assigned_node_id, priority, status, progress_pct, output_asset_id, command, error_msg, lease_until, parameters_json, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb,$18,$19)
		ON CONFLICT (id) DO UPDATE SET
			assigned_node_id = EXCLUDED.assigned_node_id,
			status = EXCLUDED.status,
			progress_pct = EXCLUDED.progress_pct,
			output_asset_id = EXCLUDED.output_asset_id,
			command = EXCLUDED.command,
			error_msg = EXCLUDED.error_msg,
			lease_until = EXCLUDED.lease_until,
			updated_at = EXCLUDED.updated_at`,
		j.JobID, j.ProjectID, j.BatchID, j.SubmitterID, j.Scene, j.RequiredCaps, j.MinVRAMMB, j.PinnedNodeID, j.AssignedNodeID, j.Priority, j.Status, j.ProgressPct, j.OutputAssetID, j.Command, j.ErrorMsg, j.LeaseUntil, string(paramsRaw), j.CreatedAt, j.UpdatedAt,
	)
	return err
}

func (r *PostgresRepository) GetJob(ctx context.Context, jobID string) (protocol.JobRecord, bool, error) {
	var j protocol.JobRecord
	var paramsRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, project_id, batch_id, submitter_id, scene, required_caps, min_vram_mb, pinned_node_id, assigned_node_id, priority, status, progress_pct, output_asset_id, command, error_msg, lease_until, parameters_json, created_at, updated_at
		FROM jobs WHERE id = $1`, jobID,
	).Scan(&j.JobID, &j.ProjectID, &j.BatchID, &j.SubmitterID, &j.Scene, &j.RequiredCaps, &j.MinVRAMMB, &j.PinnedNodeID, &j.AssignedNodeID, &j.Priority, &j.Status, &j.ProgressPct, &j.OutputAssetID, &j.Command, &j.ErrorMsg, &j.LeaseUntil, &paramsRaw, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.JobRecord{}, false, nil
	}
	if err != nil {
		return protocol.JobRecord{}, false, err
	}
	_ = json.Unmarshal(paramsRaw, &j.ParametersJSON)
	return j, true, nil
}

func (r *PostgresRepository) ListJobs(ctx context.Context) ([]protocol.JobRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, project_id, batch_id, submitter_id, scene, required_caps, min_vram_mb, pinned_node_id, assigned_node_id, priority, status, progress_pct, output_asset_id, command, error_msg, lease_until, parameters_json, created_at, updated_at
		FROM jobs ORDER BY created_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.JobRecord
	for rows.Next() {
		var j protocol.JobRecord
		var paramsRaw []byte
		if err := rows.Scan(&j.JobID, &j.ProjectID, &j.BatchID, &j.SubmitterID, &j.Scene, &j.RequiredCaps, &j.MinVRAMMB, &j.PinnedNodeID, &j.AssignedNodeID, &j.Priority, &j.Status, &j.ProgressPct, &j.OutputAssetID, &j.Command, &j.ErrorMsg, &j.LeaseUntil, &paramsRaw, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(paramsRaw, &j.ParametersJSON)
		out = append(out, j)
	}
	return out, nil
}

func (r *PostgresRepository) SaveBatch(ctx context.Context, b protocol.BatchRunRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO batch_runs (id, project_id, name, scene, prompt_template, total_items, completed_items, failed_items, job_ids, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET completed_items = EXCLUDED.completed_items, failed_items = EXCLUDED.failed_items`,
		b.ID, b.ProjectID, b.Name, b.Scene, b.PromptTemplate, b.TotalItems, b.CompletedItems, b.FailedItems, b.JobIDs, b.CreatedAt,
	)
	return err
}

func (r *PostgresRepository) ListBatches(ctx context.Context, projectID string) ([]protocol.BatchRunRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, project_id, name, scene, prompt_template, total_items, completed_items, failed_items, job_ids, created_at
		FROM batch_runs WHERE ($1 = '' OR project_id = $1) ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.BatchRunRecord
	for rows.Next() {
		var b protocol.BatchRunRecord
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.Name, &b.Scene, &b.PromptTemplate, &b.TotalItems, &b.CompletedItems, &b.FailedItems, &b.JobIDs, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *PostgresRepository) SavePipeline(ctx context.Context, p protocol.ReviewPipelineRecord, items []protocol.ReviewItemRecord) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		INSERT INTO review_pipelines (id, project_id, name, description, round_num, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, p.ID, p.ProjectID, p.Name, p.Description, p.RoundNum, p.CreatedAt); err != nil {
		return err
	}
	for _, it := range items {
		annRaw, _ := json.Marshal(it.Annotations)
		if _, err := tx.Exec(ctx, `
			INSERT INTO review_items (id, pipeline_id, project_id, shot_id, asset_id, grade, note, reroll_count, locked_by_director, annotations_json, version, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12)`,
			it.ID, it.PipelineID, it.ProjectID, it.ShotID, it.AssetID, it.Grade, it.Note, it.RerollCount, it.LockedByDirector, string(annRaw), it.Version, it.UpdatedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListPipelines(ctx context.Context, projectID string) ([]protocol.ReviewPipelineRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, project_id, name, description, round_num, created_at
		FROM review_pipelines WHERE ($1 = '' OR project_id = $1) ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.ReviewPipelineRecord
	for rows.Next() {
		var p protocol.ReviewPipelineRecord
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.Name, &p.Description, &p.RoundNum, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *PostgresRepository) ListReviewItems(ctx context.Context, pipelineID string) ([]protocol.ReviewItemRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, pipeline_id, project_id, shot_id, asset_id, grade, note, reroll_count, locked_by_director, annotations_json, version, updated_at
		FROM review_items WHERE pipeline_id = $1 ORDER BY shot_id`, pipelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.ReviewItemRecord
	for rows.Next() {
		var it protocol.ReviewItemRecord
		var annRaw []byte
		if err := rows.Scan(&it.ID, &it.PipelineID, &it.ProjectID, &it.ShotID, &it.AssetID, &it.Grade, &it.Note, &it.RerollCount, &it.LockedByDirector, &annRaw, &it.Version, &it.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(annRaw, &it.Annotations)
		out = append(out, it)
	}
	return out, nil
}

func (r *PostgresRepository) GetReviewItem(ctx context.Context, itemID string) (protocol.ReviewItemRecord, bool, error) {
	var it protocol.ReviewItemRecord
	var annRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, pipeline_id, project_id, shot_id, asset_id, grade, note, reroll_count, locked_by_director, annotations_json, version, updated_at
		FROM review_items WHERE id = $1`, itemID,
	).Scan(&it.ID, &it.PipelineID, &it.ProjectID, &it.ShotID, &it.AssetID, &it.Grade, &it.Note, &it.RerollCount, &it.LockedByDirector, &annRaw, &it.Version, &it.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.ReviewItemRecord{}, false, nil
	}
	if err != nil {
		return protocol.ReviewItemRecord{}, false, err
	}
	_ = json.Unmarshal(annRaw, &it.Annotations)
	return it, true, nil
}

func (r *PostgresRepository) UpdateReviewItemOptimistic(ctx context.Context, next protocol.ReviewItemRecord, expectedVersion int64) (protocol.ReviewItemRecord, error) {
	annRaw, _ := json.Marshal(next.Annotations)
	var newVer int64
	err := r.pool.QueryRow(ctx, `
		UPDATE review_items
		SET grade = $2, note = $3, reroll_count = $4, locked_by_director = $5, annotations_json = $6::jsonb, version = version + 1, updated_at = $7
		WHERE id = $1 AND ($8 <= 0 OR version = $8)
		RETURNING version`,
		next.ID, next.Grade, next.Note, next.RerollCount, next.LockedByDirector, string(annRaw), next.UpdatedAt, expectedVersion,
	).Scan(&newVer)
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.ReviewItemRecord{}, errs.New(errs.CodeConflict, "optimistic lock conflict on review shot")
	}
	if err != nil {
		return protocol.ReviewItemRecord{}, err
	}
	next.Version = newVer
	return next, nil
}

func (r *PostgresRepository) SaveConversation(ctx context.Context, c protocol.ChatConversationRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_conversations (id, project_id, title, model, system_prompt, target_node_id, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, updated_at = EXCLUDED.updated_at`,
		c.ID, c.ProjectID, c.Title, c.Model, c.SystemPrompt, c.TargetNodeID, c.UpdatedAt,
	)
	return err
}

func (r *PostgresRepository) ListConversations(ctx context.Context, projectID string) ([]protocol.ChatConversationRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, project_id, title, model, system_prompt, target_node_id, updated_at
		FROM chat_conversations WHERE ($1 = '' OR project_id = $1) ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.ChatConversationRecord
	for rows.Next() {
		var c protocol.ChatConversationRecord
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Title, &c.Model, &c.SystemPrompt, &c.TargetNodeID, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *PostgresRepository) AppendChatMessage(ctx context.Context, m protocol.ChatMessageRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_messages (id, conversation_id, role, content, executed_node_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		m.ID, m.ConversationID, m.Role, m.Content, m.ExecutedNodeID, m.CreatedAt,
	)
	return err
}

func (r *PostgresRepository) ListChatMessages(ctx context.Context, conversationID string) ([]protocol.ChatMessageRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, conversation_id, role, content, executed_node_id, created_at
		FROM chat_messages WHERE conversation_id = $1 ORDER BY created_at ASC`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.ChatMessageRecord
	for rows.Next() {
		var m protocol.ChatMessageRecord
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.ExecutedNodeID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
