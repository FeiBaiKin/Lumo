-- +goose Up
-- 邮箱验证与密码重置的一次性令牌。

CREATE TABLE account_tokens (
    token_hash VARCHAR(64) PRIMARY KEY,
    user_id    BIGINT      NOT NULL,
    purpose    VARCHAR(32) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    -- 消费即写时间戳而不是删行：留痕才能回答「这个链接是不是被用过了」。
    used_at    DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT account_tokens_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT account_tokens_purpose CHECK (purpose IN ('verify_email', 'reset_password'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX account_tokens_user_idx ON account_tokens (user_id, purpose);
CREATE INDEX account_tokens_expires_idx ON account_tokens (expires_at);

-- +goose Down
DROP TABLE account_tokens;
