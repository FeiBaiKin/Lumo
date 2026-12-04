-- +goose Up
-- 阶段 1 只建立 Extension 通用表。
-- 强类型核心表（文章、用户等）随阶段 2、3 的功能一并加入各自的迁移文件。

CREATE TABLE extensions (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    api_group   VARCHAR(191) NOT NULL,
    version     VARCHAR(64)  NOT NULL,
    kind        VARCHAR(128) NOT NULL,
    name        VARCHAR(128) NOT NULL,
    spec        JSON         NOT NULL DEFAULT (JSON_OBJECT()),
    created_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    -- name 为 DNS-1123：小写字母数字与连字符，不以连字符开头或结尾
    CONSTRAINT extensions_name_dns1123 CHECK (name COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    -- 同一 group/version/kind 下 name 唯一
    CONSTRAINT extensions_unique UNIQUE (api_group, version, kind, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 按 kind 列表查询是最常见的访问模式
CREATE INDEX extensions_kind_idx ON extensions (api_group, version, kind);

-- +goose Down
DROP TABLE extensions;
