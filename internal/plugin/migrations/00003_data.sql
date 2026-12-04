-- +goose Up
-- 插件的键值存储：零碎状态、计数器、缓存。值是 JSON，可设过期时间。
-- 不挂外键：站长卸载插件时可以选择保留数据，数据要能比插件记录活得久。
CREATE TABLE plugin_kv (
    plugin      VARCHAR(64)  NOT NULL,
    `key`       VARCHAR(200) NOT NULL,
    value       JSON         NOT NULL,
    expires_at  DATETIME(6)  NULL,
    updated_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (plugin, `key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 过期清理按到期时间扫描
CREATE INDEX plugin_kv_expires_idx ON plugin_kv (expires_at);

-- 设置不再随插件记录级联删除：卸载时是否清除由代码显式决定。
ALTER TABLE plugin_settings DROP FOREIGN KEY plugin_settings_plugin_fkey;

-- 卸载了、但站长选择保留数据的插件。
CREATE TABLE plugin_retained (
    name          VARCHAR(64)  PRIMARY KEY,
    display_name  VARCHAR(128) NOT NULL,
    version       VARCHAR(64)  NOT NULL,
    retained_at   DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE plugin_retained;
DELETE FROM plugin_settings WHERE plugin NOT IN (SELECT name FROM plugins);
ALTER TABLE plugin_settings
    ADD CONSTRAINT plugin_settings_plugin_fkey FOREIGN KEY (plugin) REFERENCES plugins (name) ON DELETE CASCADE;
DROP TABLE plugin_kv;
