-- +goose Up
-- 主题系统。

-- 主题设置值：每个主题的每个分组一行。
CREATE TABLE theme_settings (
    theme       VARCHAR(64) NOT NULL,
    group_name  VARCHAR(64) NOT NULL,
    `values`    JSON        NOT NULL DEFAULT (JSON_OBJECT()),
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (theme, group_name),
    CONSTRAINT theme_settings_theme_format CHECK (theme COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    CONSTRAINT theme_settings_group_format CHECK (group_name COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    CONSTRAINT theme_settings_values_is_object CHECK (JSON_TYPE(`values`) = 'OBJECT')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 当前启用的主题。单行表：用 CHECK (id = 1) 保证它只能有一行。
CREATE TABLE theme_state (
    id          INT         PRIMARY KEY DEFAULT 1,
    active      VARCHAR(64) NOT NULL DEFAULT '',
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT theme_state_single_row CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE theme_state;
DROP TABLE theme_settings;
