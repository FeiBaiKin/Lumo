-- +goose Up
-- 个人中心的封面图（只存 URL，不存文件）。

ALTER TABLE users ADD COLUMN banner_url VARCHAR(1024) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN banner_url;
