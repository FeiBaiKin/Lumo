-- +goose Up
-- 评论。依赖 content 模块的 posts 表：modules.go 中 content 必须先于 comment 注册。

CREATE TABLE comments (
    id           BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    -- 评论挂在文章或页面上，两者同为 posts 表的行
    post_id      BIGINT        NOT NULL,
    -- 回复树：删父评论时整条子树一并消失，不留悬空回复
    parent_id    BIGINT        NULL,
    -- 已登录用户的评论带 user_id；用户注销后置空，评论本身保留
    user_id      BIGINT        NULL,
    author_name  VARCHAR(64)   NOT NULL,
    -- 邮箱是个人信息：只在 Console 平面出现，前台响应绝不带上
    author_email VARCHAR(254)  NOT NULL DEFAULT '',
    author_url   VARCHAR(512)  NOT NULL DEFAULT '',
    -- content 是访客提交的原文（纯文本，不接受 HTML）
    content      MEDIUMTEXT    NOT NULL,
    -- content_html 是转义并线性化后的展示版本，主题只消费它
    content_html MEDIUMTEXT    NOT NULL DEFAULT (''),
    status       VARCHAR(16)   NOT NULL DEFAULT 'pending',
    -- 留痕用于反垃圾与封禁，不对外暴露
    ip           VARCHAR(64)   NOT NULL DEFAULT '',
    user_agent   VARCHAR(512)  NOT NULL DEFAULT '',
    created_at   DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at   DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT comments_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT comments_parent_fkey FOREIGN KEY (parent_id) REFERENCES comments (id) ON DELETE CASCADE,
    CONSTRAINT comments_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT comments_status_check CHECK (status IN ('pending', 'approved', 'spam')),
    CONSTRAINT comments_author_name_length CHECK (CHAR_LENGTH(author_name) BETWEEN 1 AND 64),
    CONSTRAINT comments_author_email_length CHECK (CHAR_LENGTH(author_email) <= 254),
    CONSTRAINT comments_author_url_length CHECK (CHAR_LENGTH(author_url) <= 512),
    CONSTRAINT comments_content_length CHECK (CHAR_LENGTH(content) BETWEEN 1 AND 10000)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 前台按文章取已通过的评论，按时间正序
CREATE INDEX comments_post_idx ON comments (post_id, status, created_at);
-- 后台按状态翻审核队列
CREATE INDEX comments_status_idx ON comments (status, created_at DESC);
CREATE INDEX comments_parent_idx ON comments (parent_id);
-- 限流要按 IP 查最近一条
CREATE INDEX comments_ip_idx ON comments (ip, created_at DESC);

-- +goose Down
DROP TABLE comments;
