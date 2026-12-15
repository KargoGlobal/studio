-- +goose Up
-- A service account is a users row that can't log in, administer or leave its company, so RBAC works unchanged.
ALTER TABLE users ADD COLUMN is_service_account BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT users_service_account_member CHECK (NOT is_service_account OR (
        oidc_sub IS NULL AND NOT is_super_admin AND company_role IS NOT DISTINCT FROM 'member'));

-- Only the token's SHA-256 is stored (it is shown once); token_end tells tokens apart.
CREATE TABLE service_account_tokens (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label       TEXT NOT NULL,
    token_hash  BYTEA NOT NULL UNIQUE,
    token_end   TEXT NOT NULL,
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ
);
CREATE INDEX idx_service_account_tokens_user ON service_account_tokens(user_id);

ALTER TABLE audit_log DROP CONSTRAINT audit_log_target_type_check,
    ADD CONSTRAINT audit_log_target_type_check CHECK (target_type IN (
        'company','company_member','team','team_member','flagset','api_key','flag',
        'service_account','service_account_token'
    ));

-- +goose Down
DELETE FROM audit_log WHERE target_type IN ('service_account','service_account_token');
ALTER TABLE audit_log DROP CONSTRAINT audit_log_target_type_check,
    ADD CONSTRAINT audit_log_target_type_check CHECK (target_type IN (
        'company','company_member','team','team_member','flagset','api_key','flag'
    ));
DROP TABLE service_account_tokens;
DELETE FROM users WHERE is_service_account;
ALTER TABLE users DROP CONSTRAINT users_service_account_member, DROP COLUMN is_service_account;
