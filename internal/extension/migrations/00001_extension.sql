-- +goose Up
-- Extension 平面按 URL 里的复数段寻址，而核心表 extensions 只存单数 kind。
-- 把 kind 到复数段的映射结果存成一列，按地址取记录可直接走索引。

ALTER TABLE extensions ADD COLUMN resource VARCHAR(128) NOT NULL DEFAULT '';

-- 兜底回填，与 Go 侧 Resource() 分支逐条对应。
UPDATE extensions SET resource = CASE
    WHEN LOWER(kind) REGEXP '(s|x|z|ch|sh)$' THEN CONCAT(LOWER(kind), 'es')
    WHEN LOWER(kind) REGEXP '[^aeiou]y$'     THEN CONCAT(LEFT(LOWER(kind), CHAR_LENGTH(kind) - 1), 'ies')
    ELSE CONCAT(LOWER(kind), 's')
END;

ALTER TABLE extensions ALTER COLUMN resource DROP DEFAULT;
ALTER TABLE extensions ADD CONSTRAINT extensions_resource_format CHECK (resource COLLATE utf8mb4_bin REGEXP '^[a-z][a-z0-9]*$');

-- 同一 (分组, 版本, 复数段) 下名称唯一，同时服务列表与单条查询。
CREATE UNIQUE INDEX extensions_resource_name_key ON extensions (api_group, version, resource, name);

-- +goose Down
DROP INDEX extensions_resource_name_key ON extensions;
ALTER TABLE extensions DROP CONSTRAINT extensions_resource_format;
ALTER TABLE extensions DROP COLUMN resource;
