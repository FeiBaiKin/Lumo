-- +goose Up
-- 认证与权限。

-- 用户表。
CREATE TABLE users (
    id            BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username      VARCHAR(64)   NOT NULL,
    email         VARCHAR(254)  NOT NULL,
    -- argon2id PHC 格式哈希，明文密码不落库
    password_hash VARCHAR(255)  NOT NULL,
    display_name  VARCHAR(128)  NOT NULL DEFAULT '',
    avatar_url    VARCHAR(1024) NOT NULL DEFAULT '',
    bio           TEXT          NOT NULL DEFAULT (''),
    -- 停用的账号保留数据但不能登录，优于直接删除（其内容仍需归属）
    disabled      BOOLEAN       NOT NULL DEFAULT false,
    last_login_at DATETIME(6)   NULL,
    created_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    -- 用户名为 DNS-1123 风格：小写字母数字与连字符，便于作为作者页 URL 片段
    CONSTRAINT users_username_format CHECK (username COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    CONSTRAINT users_username_length CHECK (CHAR_LENGTH(username) BETWEEN 2 AND 64),
    CONSTRAINT users_email_format CHECK (LOCATE('@', email) > 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- utf8mb4_unicode_ci 排序规则天然大小写不敏感：避免 Alice 与 alice 同时存在造成登录歧义
CREATE UNIQUE INDEX users_username_key ON users (username);
CREATE UNIQUE INDEX users_email_key ON users (email);

-- 角色表。内置角色由程序保证存在，builtin 标记防止被删除。
CREATE TABLE roles (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    label       VARCHAR(128) NOT NULL DEFAULT '',
    description VARCHAR(512) NOT NULL DEFAULT '',
    -- 权限串集合，存为 JSON 数组以便整体读写
    permissions JSON         NOT NULL DEFAULT (JSON_ARRAY()),
    builtin     BOOLEAN      NOT NULL DEFAULT false,
    created_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT roles_name_format CHECK (name COLLATE utf8mb4_bin REGEXP '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$'),
    CONSTRAINT roles_permissions_is_array CHECK (JSON_TYPE(permissions) = 'ARRAY')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE UNIQUE INDEX roles_name_key ON roles (name);

-- 用户与角色多对多。
CREATE TABLE user_roles (
    user_id     BIGINT      NOT NULL,
    role_id     BIGINT      NOT NULL,
    granted_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (user_id, role_id),
    CONSTRAINT user_roles_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT user_roles_role_fkey FOREIGN KEY (role_id) REFERENCES roles (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX user_roles_role_idx ON user_roles (role_id);

-- 服务端会话。Cookie 里只放会话令牌明文，库中仅存 SHA-256 哈希。
CREATE TABLE sessions (
    token_hash   VARCHAR(64)  PRIMARY KEY,
    user_id      BIGINT       NOT NULL,
    -- CSRF 令牌与会话绑定，走双提交校验
    csrf_token   VARCHAR(128) NOT NULL,
    user_agent   VARCHAR(512) NOT NULL DEFAULT '',
    ip           VARCHAR(64)  NOT NULL DEFAULT '',
    expires_at   DATETIME(6)  NOT NULL,
    created_at   DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    -- 滑动过期需要记录最近活跃时间
    last_seen_at DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT sessions_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX sessions_user_idx ON sessions (user_id);
-- 清理过期会话的定期任务按此索引扫描
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- Personal Access Token，供无头调用（仅存哈希）。
CREATE TABLE access_tokens (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    -- 令牌的 SHA-256 哈希（十六进制），明文仅在创建时返回一次
    token_hash   VARCHAR(64)  NOT NULL,
    -- 令牌前缀，用于在 UI 中区分展示（如 lumo_pat_ab12…），不足以用于认证
    token_hint   VARCHAR(32)  NOT NULL DEFAULT '',
    user_id      BIGINT       NOT NULL,
    name         VARCHAR(128) NOT NULL,
    -- 令牌可持有用户权限的子集
    scopes       JSON         NOT NULL DEFAULT (JSON_ARRAY()),
    -- NULL 表示永不过期
    expires_at   DATETIME(6)  NULL,
    last_used_at DATETIME(6)  NULL,
    created_at   DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT access_tokens_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT access_tokens_scopes_is_array CHECK (JSON_TYPE(scopes) = 'ARRAY'),
    CONSTRAINT access_tokens_name_length CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 128)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE UNIQUE INDEX access_tokens_hash_key ON access_tokens (token_hash);
CREATE INDEX access_tokens_user_idx ON access_tokens (user_id);

-- +goose Down
DROP TABLE access_tokens;
DROP TABLE sessions;
DROP TABLE user_roles;
DROP TABLE roles;
DROP TABLE users;
