-- +goose Up
-- 收藏：已登录用户把一篇内容标记下来，日后在「我的收藏」里找回。
-- 依赖 content 模块的 posts 表：modules.go 中 content 必须先于 favorite 注册。

CREATE TABLE favorites (
    id         BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT      NOT NULL,
    post_id    BIGINT      NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT favorites_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT favorites_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    -- 同一个人对同一篇只能有一条，判重交给唯一约束
    CONSTRAINT favorites_user_post_key UNIQUE (user_id, post_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 收藏页按收藏时间倒序翻页
CREATE INDEX favorites_user_idx ON favorites (user_id, created_at DESC);
-- 文章页统计被收藏次数
CREATE INDEX favorites_post_idx ON favorites (post_id);

-- +goose Down
DROP TABLE favorites;
