package database

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"
)

// ClaimRun 为名为 name 的周期任务认领本轮执行权，返回 true 表示本实例该执行。
//
// 多实例部署时每个实例的定时器都会触发。认领分两步原子完成：
// 先用 INSERT IGNORE 抢占首次执行；若行已存在，再按 last_run_at <= NOW(6) - gap 做条件 UPDATE，
// 由 InnoDB 行锁保证同一周期内仅有一个实例命中。
//
// 认领后任务失败不回滚认领：下一轮再试，失败本身由调用方记日志。
func ClaimRun(ctx context.Context, db bun.IDB, name string, every time.Duration) (bool, error) {
	// 留一成余量：定时器的抖动会让「刚好一个周期」的认领偶尔落空，
	// 于是整整跳过一轮。
	gap := every - every/10

	res, err := db.NewRaw(`INSERT IGNORE INTO job_runs (name, last_run_at) VALUES (?, NOW(6))`, name).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("认领周期任务 %s: %w", name, err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return true, nil
	}

	res, err = db.NewRaw(
		`UPDATE job_runs SET last_run_at = NOW(6)
		  WHERE name = ? AND last_run_at <= DATE_SUB(NOW(6), INTERVAL ? MICROSECOND)`,
		name, gap.Microseconds(),
	).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("认领周期任务 %s: %w", name, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
