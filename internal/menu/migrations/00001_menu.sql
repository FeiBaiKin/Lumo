-- +goose Up
-- 菜单。

CREATE TABLE menus (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    -- slug 是主题引用菜单的键，全局唯一
    slug        VARCHAR(128) NOT NULL,
    description VARCHAR(512) NOT NULL DEFAULT '',
    created_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT menus_name_length CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 64),
    CONSTRAINT menus_slug_format CHECK (slug REGEXP '^[^[:space:]/]{1,128}$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE UNIQUE INDEX menus_slug_key ON menus (slug);

CREATE TABLE menu_items (
    id          BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    menu_id     BIGINT        NOT NULL,
    -- 邻接表；删除父项时子项一并消失，避免留下悬空的二级菜单
    parent_id   BIGINT        NULL,
    position    INT           NOT NULL DEFAULT 0,
    label       VARCHAR(128)  NOT NULL,
    -- type 决定 url 是自动解析还是手填
    type        VARCHAR(16)   NOT NULL DEFAULT 'custom',
    target_id   BIGINT        NULL,
    url         VARCHAR(1024) NOT NULL DEFAULT '',
    -- 新窗口打开与 rel 属性
    target      VARCHAR(16)   NOT NULL DEFAULT '',
    rel         VARCHAR(128)  NOT NULL DEFAULT '',
    visible     BOOLEAN       NOT NULL DEFAULT true,
    created_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT menu_items_menu_fkey FOREIGN KEY (menu_id) REFERENCES menus (id) ON DELETE CASCADE,
    CONSTRAINT menu_items_parent_fkey FOREIGN KEY (parent_id) REFERENCES menu_items (id) ON DELETE CASCADE,
    CONSTRAINT menu_items_type_check CHECK (type IN ('custom', 'post', 'page', 'category', 'tag')),
    CONSTRAINT menu_items_label_length CHECK (CHAR_LENGTH(label) BETWEEN 1 AND 128),
    CONSTRAINT menu_items_target_check CHECK (target IN ('', '_blank')),
    CONSTRAINT menu_items_url_length CHECK (CHAR_LENGTH(url) <= 1024),
    -- 内部关联型条目必须有 target_id；自定义链接必须有 url
    CONSTRAINT menu_items_target_id_required CHECK (type = 'custom' OR target_id IS NOT NULL),
    CONSTRAINT menu_items_url_required CHECK (type <> 'custom' OR url <> '')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE INDEX menu_items_menu_idx ON menu_items (menu_id, parent_id, position);
CREATE INDEX menu_items_parent_idx ON menu_items (parent_id);

-- +goose Down
DROP TABLE menu_items;
DROP TABLE menus;
