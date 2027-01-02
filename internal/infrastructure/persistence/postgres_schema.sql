-- telax-manager
-- internal/infrastructure/persistence/postgres_schema.sql    2027-01-01
--
-- @link    : https://github.com/shezw/telax-manager
-- @author  : shezw
-- @email   : hello@shezw.com

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    passcode_hash TEXT NOT NULL DEFAULT '',
    global_role TEXT NOT NULL DEFAULT 'artist',
    roles TEXT[] NOT NULL DEFAULT '{artist}',
    custom_actions TEXT[] NOT NULL DEFAULT '{}',
    denied_actions TEXT[] NOT NULL DEFAULT '{}',
    disabled BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE users ADD COLUMN IF NOT EXISTS roles TEXT[] NOT NULL DEFAULT '{artist}';
ALTER TABLE users ADD COLUMN IF NOT EXISTS custom_actions TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE users ADD COLUMN IF NOT EXISTS denied_actions TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS auth_policies (
    id TEXT PRIMARY KEY,
    policy_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_sessions (
    session_id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    username TEXT NOT NULL,
    device_name TEXT NOT NULL DEFAULT '',
    roles_snapshot TEXT[] NOT NULL DEFAULT '{}',
    issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_renewed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    owner_id TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS project_members (
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

CREATE TABLE IF NOT EXISTS pairing_tokens (
    id TEXT PRIMARY KEY,
    pin_code TEXT NOT NULL,
    role TEXT NOT NULL,
    cert_thumbprint TEXT NOT NULL DEFAULT '',
    max_uses INT NOT NULL DEFAULT 1,
    used_count INT NOT NULL DEFAULT 0,
    failed_attempts INT NOT NULL DEFAULT 0,
    max_failures INT NOT NULL DEFAULT 5,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS nodes (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    os TEXT NOT NULL,
    arch TEXT NOT NULL,
    p2p_endpoint TEXT NOT NULL DEFAULT '',
    install_dir TEXT NOT NULL DEFAULT '',
    download_dir TEXT NOT NULL DEFAULT '',
    seeding_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    seeding_quota_gb BIGINT NOT NULL DEFAULT 0,
    capabilities TEXT[] NOT NULL DEFAULT '{}',
    installed_packs TEXT[] NOT NULL DEFAULT '{}',
    gpus_json JSONB NOT NULL DEFAULT '[]'::JSONB,
    metrics_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    resource_dirs_json JSONB NOT NULL DEFAULT '[]'::JSONB,
    active_jobs INT NOT NULL DEFAULT 0,
    online BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE nodes ADD COLUMN IF NOT EXISTS install_dir TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS download_dir TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS metrics_json JSONB NOT NULL DEFAULT '{}'::JSONB;
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS resource_dirs_json JSONB NOT NULL DEFAULT '[]'::JSONB;

CREATE TABLE IF NOT EXISTS public_resources (
    id TEXT PRIMARY KEY,
    node_id TEXT NOT NULL,
    node_name TEXT NOT NULL DEFAULT '',
    node_online BOOLEAN NOT NULL DEFAULT TRUE,
    p2p_endpoint TEXT NOT NULL DEFAULT '',
    dir_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'models',
    node_path TEXT NOT NULL DEFAULT '',
    node_max_perm TEXT NOT NULL DEFAULT 'read_download',
    default_user_perm TEXT NOT NULL DEFAULT 'read_download',
    user_permissions_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    file_count INT NOT NULL DEFAULT 0,
    total_bytes BIGINT NOT NULL DEFAULT 0,
    files_json JSONB NOT NULL DEFAULT '[]'::JSONB,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS blobs (
    blob_sha256 TEXT PRIMARY KEY,
    logical_name TEXT NOT NULL,
    kind TEXT NOT NULL,
    total_bytes BIGINT NOT NULL,
    chunk_size BIGINT NOT NULL,
    chunks_json JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS blob_locations (
    blob_sha256 TEXT NOT NULL REFERENCES blobs(blob_sha256) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    p2p_endpoint TEXT NOT NULL,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (blob_sha256, node_id)
);

CREATE TABLE IF NOT EXISTS assets (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    creator_id TEXT NOT NULL DEFAULT '',
    executed_node_id TEXT NOT NULL DEFAULT '',
    scene TEXT NOT NULL DEFAULT '',
    favorite BOOLEAN NOT NULL DEFAULT FALSE,
    blob_sha256 TEXT NOT NULL,
    thumb_sha256 TEXT NOT NULL DEFAULT '',
    scrub_sha256 TEXT NOT NULL DEFAULT '',
    media_meta_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    params_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    command TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_assets_params_gin ON assets USING GIN (params_json);
CREATE INDEX IF NOT EXISTS idx_assets_project_created ON assets (project_id, created_at DESC);

CREATE TABLE IF NOT EXISTS jobs (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    batch_id TEXT NOT NULL DEFAULT '',
    submitter_id TEXT NOT NULL DEFAULT '',
    scene TEXT NOT NULL,
    required_caps TEXT[] NOT NULL DEFAULT '{}',
    min_vram_mb BIGINT NOT NULL DEFAULT 0,
    pinned_node_id TEXT NOT NULL DEFAULT '',
    assigned_node_id TEXT NOT NULL DEFAULT '',
    priority INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'queued',
    progress_pct INT NOT NULL DEFAULT 0,
    output_asset_id TEXT NOT NULL DEFAULT '',
    command TEXT NOT NULL DEFAULT '',
    error_msg TEXT NOT NULL DEFAULT '',
    lease_until TIMESTAMPTZ,
    parameters_json JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_jobs_dispatch ON jobs (status, priority DESC, created_at ASC);

CREATE TABLE IF NOT EXISTS batch_runs (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    scene TEXT NOT NULL,
    prompt_template TEXT NOT NULL DEFAULT '',
    total_items INT NOT NULL DEFAULT 0,
    completed_items INT NOT NULL DEFAULT 0,
    failed_items INT NOT NULL DEFAULT 0,
    job_ids TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS review_pipelines (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    round_num INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS review_items (
    id TEXT PRIMARY KEY,
    pipeline_id TEXT NOT NULL REFERENCES review_pipelines(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    shot_id TEXT NOT NULL,
    asset_id TEXT NOT NULL,
    grade TEXT NOT NULL DEFAULT 'PENDING',
    note TEXT NOT NULL DEFAULT '',
    reroll_count INT NOT NULL DEFAULT 0,
    locked_by_director BOOLEAN NOT NULL DEFAULT FALSE,
    annotations_json JSONB NOT NULL DEFAULT '[]'::JSONB,
    version BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS chat_conversations (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    title TEXT NOT NULL,
    model TEXT NOT NULL DEFAULT '',
    system_prompt TEXT NOT NULL DEFAULT '',
    target_node_id TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS chat_messages (
    id TEXT PRIMARY KEY,
    conversation_id TEXT NOT NULL REFERENCES chat_conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    executed_node_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
