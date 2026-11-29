-- NULL while the account is active; the time it was disabled otherwise.
ALTER TABLE users ADD COLUMN disabled_at INTEGER;
-- Sessions are valid only while their epoch equals their user's; bumping the
-- user's epoch revokes all of them at once.
ALTER TABLE users ADD COLUMN session_epoch INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0;
