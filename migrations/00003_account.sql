-- +goose Up
-- 前台自助注册所需字段。

ALTER TABLE users ADD COLUMN email_verified_at DATETIME(6) NULL;

-- 既有账号一律视为已验证，避免把现有管理员锁在门外。
UPDATE users SET email_verified_at = NOW(6) WHERE email_verified_at IS NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN email_verified_at;
