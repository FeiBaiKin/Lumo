-- +goose Up
-- 插件生命周期。

CREATE TABLE plugins (
    name            VARCHAR(64)   PRIMARY KEY,
    version         VARCHAR(64)   NOT NULL,
    display_name    VARCHAR(128)  NOT NULL,
    description     VARCHAR(1024) NOT NULL DEFAULT '',
    author          VARCHAR(128)  NOT NULL DEFAULT '',
    enabled         BOOLEAN       NOT NULL DEFAULT false,
    -- 清单原文：升级时用来比对，也省得为每个字段都加一列。
    manifest        JSON          NOT NULL DEFAULT (JSON_OBJECT()),
    installed_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at      DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    -- 与目录名同形（DNS-1123）
    CONSTRAINT plugins_name_dns1123 CHECK (name COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 插件的设置值。外键名显式声明，供 00003_data.sql 解除级联删除。
CREATE TABLE plugin_settings (
    plugin      VARCHAR(64) NOT NULL,
    group_name  VARCHAR(64) NOT NULL,
    `values`    JSON        NOT NULL DEFAULT (JSON_OBJECT()),
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (plugin, group_name),
    CONSTRAINT plugin_settings_plugin_fkey FOREIGN KEY (plugin) REFERENCES plugins (name) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE plugin_settings;
DROP TABLE plugins;
