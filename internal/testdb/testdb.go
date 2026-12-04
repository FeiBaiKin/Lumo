// Package testdb 给集成测试提供一个用完即删的独立测试数据库。
//
// 连接串只从 LUMO_TEST_DSN 取，没设时跳过测试，所以不带数据库也能跑 go test。
// 库名必须含 test：同一实例上还有开发库和别的项目的库，连错一次就是一次事故，
// 这道闸门不能靠人记。每次调用建一个随机命名的库，测试结束连同里面的表一起删掉，
// 多个测试包并行跑也互不干扰。
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/FeiBaiKin/lumo/internal/config"
	"github.com/FeiBaiKin/lumo/internal/database"
	"github.com/FeiBaiKin/lumo/internal/migrate"
	"github.com/FeiBaiKin/lumo/migrations"
)

// EnvDSN 是测试库连接串所在的环境变量。
const EnvDSN = "LUMO_TEST_DSN"

// DSN 建一个新测试库，返回指向它的连接串；测试结束时删除该库。
func DSN(t testing.TB) string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(EnvDSN))
	if raw == "" {
		t.Skip("未设置 " + EnvDSN + "，跳过集成测试")
	}

	mc, err := database.ParseDSN(raw)
	if err != nil {
		t.Fatalf("%s 不是合法的连接串: %v", EnvDSN, err)
	}
	if !strings.Contains(strings.ToLower(mc.DBName), "test") {
		t.Fatalf("%s 指向的库 %q 名字里没有 test，拒绝在它上面跑测试", EnvDSN, mc.DBName)
	}

	suffix := make([]byte, 6)
	if _, randErr := rand.Read(suffix); randErr != nil {
		t.Fatal(randErr)
	}
	dbName := "lumo_test_" + hex.EncodeToString(suffix)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := database.Open(ctx, config.DatabaseConfig{DSN: raw, MaxOpenConns: 2}, false)
	if err != nil {
		t.Fatalf("连接测试库: %v", err)
	}
	createSQL := "CREATE DATABASE `" + dbName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	if _, err := admin.ExecContext(ctx, createSQL); err != nil {
		_ = admin.Close()
		t.Fatalf("建测试库: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dropCancel()
		if _, err := admin.ExecContext(dropCtx, "DROP DATABASE IF EXISTS `"+dbName+"`"); err != nil {
			t.Logf("删除测试库 %s 失败: %v", dbName, err)
		}
		_ = admin.Close()
	})

	return rewriteDBName(t, raw, dbName)
}

// rewriteDBName 把原连接串里的库名替换成 dbName，保留其余连接参数。
func rewriteDBName(t testing.TB, raw, dbName string) string {
	t.Helper()
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("解析连接串: %v", err)
		}
		u.Path = "/" + dbName
		return u.String()
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Fatalf("解析连接串: %v", err)
	}
	cfg.DBName = dbName
	return cfg.FormatDSN()
}

// Open 在新测试库上开一个连接池，测试结束时关闭。
func Open(t testing.TB) *database.DB {
	t.Helper()
	dsn := DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.DatabaseConfig{DSN: dsn, MaxOpenConns: 8}, false)
	if err != nil {
		t.Fatalf("连接测试库: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// OpenCore 在新测试库上开连接池并跑完核心迁移，给只用到核心表的测试用。
func OpenCore(t testing.TB) *database.DB {
	t.Helper()
	db := Open(t)
	migrator, err := migrate.New(db.SQLDB(), []migrate.Source{{Name: migrate.CoreName, FS: migrations.FS}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := migrator.Up(ctx); err != nil {
		t.Fatalf("核心迁移: %v", err)
	}
	return db
}
