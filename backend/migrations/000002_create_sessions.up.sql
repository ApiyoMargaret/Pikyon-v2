-- Sprint 1 canonical sessions table (source of truth:
-- docs/planning/05-database-design.md §5.3 and ADR-016).
-- Refresh tokens are never stored raw: refresh_token_hash is a
-- SHA-256 digest used for deterministic lookup on /auth/refresh.
CREATE TABLE IF NOT EXISTS sessions (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash  TEXT NOT NULL UNIQUE,
    rotated_from        UUID REFERENCES sessions(id) ON DELETE SET NULL,
    device_info         TEXT,
    ip_address          INET,
    expires_at          TIMESTAMPTZ NOT NULL,
    is_revoked          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_refresh_token_hash ON sessions(refresh_token_hash);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
-- Supabase-specific policies; skipped on plain PostgreSQL (CI/local).
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'auth' AND p.proname = 'uid') THEN
        DROP POLICY IF EXISTS sessions_select_own ON sessions;
        CREATE POLICY sessions_select_own ON sessions FOR SELECT USING (auth.uid() = user_id);
        DROP POLICY IF EXISTS sessions_delete_own ON sessions;
        CREATE POLICY sessions_delete_own ON sessions FOR DELETE USING (auth.uid() = user_id);
    END IF;
END
$$;
