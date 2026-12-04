-- +goose Up
-- 文章与独立页面。依赖 taxonomy 模块的 categories / tags 表。

CREATE TABLE posts (
    id            BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    -- 文章与页面共用一张表：发布、修订、定时、可见性逻辑只写一份
    type          VARCHAR(16)   NOT NULL,
    title         VARCHAR(256)  NOT NULL,
    -- slug 在同一类型内唯一；文章与页面走不同的前台路径，可以同名
    slug          VARCHAR(128)  NOT NULL,
    status        VARCHAR(16)   NOT NULL DEFAULT 'draft',
    visibility    VARCHAR(16)   NOT NULL DEFAULT 'public',
    -- 内容三字段：raw 原稿、content 渲染后 HTML、raw_type 原稿格式；主题只消费 content
    raw_type      VARCHAR(16)   NOT NULL DEFAULT 'html',
    raw           LONGTEXT      NOT NULL DEFAULT (''),
    content       LONGTEXT      NOT NULL DEFAULT (''),
    excerpt       TEXT          NOT NULL DEFAULT (''),
    -- 摘要是否由正文自动生成；手写摘要后为 false，正文更新不再覆盖
    excerpt_auto  BOOLEAN       NOT NULL DEFAULT true,
    cover_url     VARCHAR(1024) NOT NULL DEFAULT '',
    pinned        BOOLEAN       NOT NULL DEFAULT false,
    -- 页面可选主题提供的 page-*.html 模板；空串表示默认模板
    template      VARCHAR(128)  NOT NULL DEFAULT '',
    author_id     BIGINT        NOT NULL,
    -- 已发布：首次发布时间；定时发布：计划发布时间；草稿：NULL 或上次发布时间
    published_at  DATETIME(6)   NULL,
    trashed_at    DATETIME(6)   NULL,
    -- 扩展元数据（SEO 覆写、主题自定义字段），插件生态预留
    meta          JSON          NOT NULL DEFAULT (JSON_OBJECT()),
    created_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT posts_author_fkey FOREIGN KEY (author_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT posts_type_check CHECK (type IN ('post', 'page')),
    CONSTRAINT posts_status_check CHECK (status IN ('draft', 'published', 'scheduled', 'trashed')),
    CONSTRAINT posts_visibility_check CHECK (visibility IN ('public', 'private')),
    CONSTRAINT posts_raw_type_check CHECK (raw_type IN ('html', 'markdown')),
    CONSTRAINT posts_title_length CHECK (CHAR_LENGTH(title) BETWEEN 1 AND 256),
    CONSTRAINT posts_slug_format CHECK (slug REGEXP '^[^[:space:]/]{1,128}$'),
    CONSTRAINT posts_meta_is_object CHECK (JSON_TYPE(meta) = 'OBJECT')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE UNIQUE INDEX posts_slug_key ON posts (type, slug);
-- 前台列表：按类型与状态取，置顶优先，再按发布时间倒序
CREATE INDEX posts_list_idx ON posts (type, status, pinned DESC, published_at DESC);
CREATE INDEX posts_author_idx ON posts (author_id);
-- 定时发布扫描按状态与计划时间范围查询
CREATE INDEX posts_scheduled_idx ON posts (status, published_at);

-- 文章与分类、标签多对多；删除任一端时关联随之消失
CREATE TABLE post_categories (
    post_id     BIGINT NOT NULL,
    category_id BIGINT NOT NULL,

    PRIMARY KEY (post_id, category_id),
    CONSTRAINT post_categories_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT post_categories_category_fkey FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE INDEX post_categories_category_idx ON post_categories (category_id);

CREATE TABLE post_tags (
    post_id BIGINT NOT NULL,
    tag_id  BIGINT NOT NULL,

    PRIMARY KEY (post_id, tag_id),
    CONSTRAINT post_tags_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT post_tags_tag_fkey FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE INDEX post_tags_tag_idx ON post_tags (tag_id);

-- 修订历史：每次内容变化的完整快照，按文章保留最近若干版
CREATE TABLE post_revisions (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    post_id     BIGINT       NOT NULL,
    author_id   BIGINT       NULL,
    title       VARCHAR(256) NOT NULL,
    raw_type    VARCHAR(16)  NOT NULL,
    raw         LONGTEXT     NOT NULL,
    content     LONGTEXT     NOT NULL,
    excerpt     TEXT         NOT NULL DEFAULT (''),
    created_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT post_revisions_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT post_revisions_author_fkey FOREIGN KEY (author_id) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE INDEX post_revisions_post_idx ON post_revisions (post_id, id DESC);

-- +goose Down
DROP TABLE post_revisions;
DROP TABLE post_tags;
DROP TABLE post_categories;
DROP TABLE posts;
