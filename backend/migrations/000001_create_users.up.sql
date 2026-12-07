-- Sprint 1 canonical users table (source of truth:
-- docs/planning/05-database-design.md §5.3).
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS users (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    email               TEXT NOT NULL UNIQUE,
    email_verified      BOOLEAN NOT NULL DEFAULT FALSE,
    name                TEXT NOT NULL,
    avatar_url          TEXT,
    password_hash       TEXT,             -- NULL if Google-OAuth-only
    google_id           TEXT UNIQUE,      -- NULL if password-only
    totp_secret         TEXT,             -- AES-256 encrypted
    totp_enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    pin_hash            TEXT,             -- bcrypt, independent of password
    storage_used_bytes  BIGINT NOT NULL DEFAULT 0,
    password_changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT users_must_have_auth
        CHECK (password_hash IS NOT NULL OR google_id IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_users_google_id ON users(google_id);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
-- Supabase-specific policies; skipped on plain PostgreSQL (CI/local).
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'auth' AND p.proname = 'uid') THEN
        DROP POLICY IF EXISTS users_select_own ON users;
        CREATE POLICY users_select_own ON users FOR SELECT USING (auth.uid() = id);
        DROP POLICY IF EXISTS users_update_own ON users;
        CREATE POLICY users_update_own ON users FOR UPDATE USING (auth.uid() = id);
    END IF;
END
$$;
