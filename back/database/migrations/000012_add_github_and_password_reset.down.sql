DROP INDEX users_lower_email_idx;

ALTER TABLE users
    DROP COLUMN password_reset_requested_at,
    DROP COLUMN password_reset_expires_at,
    DROP COLUMN password_reset_token_hash,
    DROP COLUMN github_id;
