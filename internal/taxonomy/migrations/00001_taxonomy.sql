-- +goose Up
-- 分类（树形）与标签。

CREATE TABLE categories (
    id          BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    -- 父分类；删除父分类时由服务层在事务内把子分类挂到祖父分类，再用 RESTRICT 防止悬空删除
    parent_id   BIGINT        NULL,
    -- 根分类的 parent_id 为 NULL，用生成列折算为 0 参与唯一索引（避免 NULL != NULL 导致根分类重名）
    parent_key  BIGINT        GENERATED ALWAYS AS (COALESCE(parent_id, 0)) STORED,
    name        VARCHAR(64)   NOT NULL,
    -- slug 保留 Unicode（含中文），不含空白与斜杠；生成规则见 internal/slug
    slug        VARCHAR(128)  NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    cover_url   VARCHAR(1024) NOT NULL DEFAULT '',
    -- 同级排序，越小越靠前
    position    INT           NOT NULL DEFAULT 0,
    created_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT categories_parent_fkey FOREIGN KEY (parent_id) REFERENCES categories (id) ON DELETE RESTRICT,
    CONSTRAINT categories_name_length CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 64),
    CONSTRAINT categories_slug_format CHECK (slug REGEXP '^[^[:space:]/]{1,128}$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- slug 在全部分类中唯一，它是公开 URL 的一部分
CREATE UNIQUE INDEX categories_slug_key ON categories (slug);
-- 同一父分类下名称大小写不敏感唯一（utf8mb4_unicode_ci）
CREATE UNIQUE INDEX categories_sibling_name_key ON categories (parent_key, name);
-- 按父分类取子分类并排序是最常见的访问模式
CREATE INDEX categories_parent_idx ON categories (parent_id, position);

CREATE TABLE tags (
    id          BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)   NOT NULL,
    slug        VARCHAR(128)  NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    -- 展示用颜色，如 #3b82f6；空串表示使用主题默认
    color       VARCHAR(16)   NOT NULL DEFAULT '',
    created_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT tags_name_length CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 64),
    CONSTRAINT tags_slug_format CHECK (slug REGEXP '^[^[:space:]/]{1,128}$'),
    CONSTRAINT tags_color_format CHECK (color = '' OR color COLLATE utf8mb4_bin REGEXP '^#[0-9a-fA-F]{6}$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE UNIQUE INDEX tags_slug_key ON tags (slug);
-- 标签名大小写不敏感唯一（utf8mb4_unicode_ci）：Go 与 go 是同一个标签
CREATE UNIQUE INDEX tags_name_key ON tags (name);

-- +goose Down
DROP TABLE tags;
DROP TABLE categories;
