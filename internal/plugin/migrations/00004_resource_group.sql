-- +goose Up
-- 插件资源的分组从 <插件>.plugin.lumo.run 改成 io.github.feibaikin.lumo.plugin.<插件>。
-- 新分组下已有同名记录时跳过，不让迁移失败挡住启动。
UPDATE extensions AS e
LEFT JOIN (
    SELECT api_group, version, resource, name FROM extensions
) AS n
  ON n.api_group = CONCAT('io.github.feibaikin.lumo.plugin.', LEFT(e.api_group, CHAR_LENGTH(e.api_group) - CHAR_LENGTH('.plugin.lumo.run')))
 AND n.version = e.version
 AND n.resource = e.resource
 AND n.name = e.name
SET e.api_group = CONCAT('io.github.feibaikin.lumo.plugin.', LEFT(e.api_group, CHAR_LENGTH(e.api_group) - CHAR_LENGTH('.plugin.lumo.run')))
WHERE e.api_group LIKE '%.plugin.lumo.run'
  AND n.name IS NULL;

-- +goose Down
UPDATE extensions AS e
LEFT JOIN (
    SELECT api_group, version, resource, name FROM extensions
) AS o
  ON o.api_group = CONCAT(SUBSTRING(e.api_group, CHAR_LENGTH('io.github.feibaikin.lumo.plugin.') + 1), '.plugin.lumo.run')
 AND o.version = e.version
 AND o.resource = e.resource
 AND o.name = e.name
SET e.api_group = CONCAT(SUBSTRING(e.api_group, CHAR_LENGTH('io.github.feibaikin.lumo.plugin.') + 1), '.plugin.lumo.run')
WHERE e.api_group LIKE 'io.github.feibaikin.lumo.plugin.%'
  AND o.name IS NULL;
