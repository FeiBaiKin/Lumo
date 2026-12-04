-- +goose Up
-- 多实例部署要共享的两类运行时状态：固定窗口限流计数与周期任务认领时间。

CREATE TABLE rate_limits (
    `key`      VARCHAR(255) PRIMARY KEY,
    count      INT          NOT NULL,
    expires_at DATETIME(6)  NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX rate_limits_expires_at_idx ON rate_limits (expires_at);

CREATE TABLE job_runs (
    name        VARCHAR(255) PRIMARY KEY,
    last_run_at DATETIME(6)  NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE job_runs;
DROP TABLE rate_limits;
