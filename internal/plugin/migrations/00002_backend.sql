-- +goose Up
-- 站长授予过的能力（spec.capabilities 的规范化副本）。NULL 表示从没授予过。
ALTER TABLE plugins ADD COLUMN granted JSON NULL;

-- 插件被系统停用的原因；站长手动停用时为空串。
ALTER TABLE plugins ADD COLUMN disabled_reason VARCHAR(512) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE plugins DROP COLUMN disabled_reason;
ALTER TABLE plugins DROP COLUMN granted;
