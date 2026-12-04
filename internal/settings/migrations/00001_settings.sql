-- +goose Up
-- 站点设置：每个分组一行，值为合并默认值后的完整对象。

CREATE TABLE settings (
    name        VARCHAR(64) PRIMARY KEY,
    `values`    JSON        NOT NULL DEFAULT (JSON_OBJECT()),
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT settings_name_format CHECK (name COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    CONSTRAINT settings_values_is_object CHECK (JSON_TYPE(`values`) = 'OBJECT')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE settings;
