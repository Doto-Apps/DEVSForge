ALTER TABLE users
    ADD COLUMN github_id BIGINT UNIQUE,
    ADD COLUMN password_reset_token_hash TEXT UNIQUE,
    ADD COLUMN password_reset_expires_at TIMESTAMPTZ,
    ADD COLUMN password_reset_requested_at TIMESTAMPTZ;

CREATE INDEX users_lower_email_idx ON users (lower(email));
