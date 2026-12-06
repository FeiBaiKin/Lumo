// Package database 负责建立并持有 MySQL / MariaDB 数据库连接。
//
// 组合方式：go-sql-driver/mysql 提供 *sql.DB，bun 在其上提供查询构建器，
// goose 同样基于 database/sql，两者共用同一连接池。
package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/mysqldialect"
	"github.com/uptrace/bun/extra/bundebug"

	"github.com/FeiBaiKin/lumo/internal/config"
)

// DB 包装 bun 客户端与底层连接池。
type DB struct {
	*bun.DB
}

// Open 建立连接池并验证连通性。
//
// 调用方负责 Close。debug 为真时打印 SQL，仅用于开发态。
func Open(ctx context.Context, cfg config.DatabaseConfig, debug bool) (*DB, error) {
	mc, err := ParseDSN(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("解析数据库连接串: %w", err)
	}
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("构造数据库连接器: %w", err)
	}
	sqldb := sql.OpenDB(connector)

	sqldb.SetMaxOpenConns(cfg.MaxOpenConns)
	sqldb.SetMaxIdleConns(cfg.MaxIdleConns)
	sqldb.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	// 连通性必须在启动阶段确认，否则错误会延迟到第一个请求才暴露。
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := sqldb.PingContext(pingCtx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	bundb := bun.NewDB(sqldb, mysqldialect.New())
	if debug {
		bundb.AddQueryHook(bundebug.NewQueryHook(bundebug.WithVerbose(true)))
	}
	return &DB{DB: bundb}, nil
}

// ParseDSN 解析 mysql://、mariadb:// 或 go-sql-driver/mysql 原生 DSN，并补齐 Lumo 所需的会话参数。
func ParseDSN(raw string) (*mysql.Config, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("数据库连接串不能为空")
	}

	var mc *mysql.Config
	if strings.Contains(raw, "://") {
		var err error
		mc, err = parseURLDSN(raw)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		mc, err = mysql.ParseDSN(raw)
		if err != nil {
			return nil, err
		}
	}

	// 统一按 UTC 存取 DATETIME(6)，并启用 ClientFoundRows 让 UPDATE 的 RowsAffected 返回命中行数。
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.ClientFoundRows = true
	mc.MultiStatements = false
	if mc.Collation == "" {
		mc.Collation = "utf8mb4_unicode_ci"
	}
	if mc.Params == nil {
		mc.Params = map[string]string{}
	}
	mc.Params["time_zone"] = "'+00:00'"
	return mc, nil
}

// parseURLDSN 把 mysql:// 或 mariadb:// 形式的 URL 转成 mysql.Config。
func parseURLDSN(raw string) (*mysql.Config, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "mysql" && u.Scheme != "mariadb" {
		return nil, fmt.Errorf("不支持的数据库协议 %q（仅支持 mysql:// 与 mariadb://）", u.Scheme)
	}

	mc := mysql.NewConfig()
	if u.User != nil {
		mc.User = u.User.Username()
		mc.Passwd, _ = u.User.Password()
	}

	q := u.Query()
	if sock := q.Get("socket"); sock != "" {
		mc.Net = "unix"
		mc.Addr = sock
		q.Del("socket")
	} else {
		host, port, splitErr := net.SplitHostPort(u.Host)
		if splitErr != nil {
			host = u.Host
			port = "3306"
		}
		if host == "" {
			host = "127.0.0.1"
		}
		if port == "" {
			port = "3306"
		}
		mc.Net = "tcp"
		mc.Addr = net.JoinHostPort(host, port)
	}
	mc.DBName = strings.TrimPrefix(u.Path, "/")

	if tlsVal := q.Get("tls"); tlsVal != "" {
		mc.TLSConfig = tlsVal
		q.Del("tls")
	} else if sslMode := q.Get("sslmode"); sslMode != "" {
		mc.TLSConfig = MapSSLModeToTLS(sslMode)
		q.Del("sslmode")
	}

	if err := applyURLQueryParams(mc, q); err != nil {
		return nil, err
	}
	return mc, nil
}

// applyURLQueryParams 把 URL 查询串里剩余的参数映射到 mysql.Config 或会话变量。
func applyURLQueryParams(mc *mysql.Config, q url.Values) error {
	for k, vals := range q {
		if len(vals) == 0 {
			continue
		}
		v := vals[len(vals)-1]
		switch k {
		case "timeout":
			d, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("参数 timeout 无效: %w", err)
			}
			mc.Timeout = d
		case "readTimeout":
			d, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("参数 readTimeout 无效: %w", err)
			}
			mc.ReadTimeout = d
		case "writeTimeout":
			d, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("参数 writeTimeout 无效: %w", err)
			}
			mc.WriteTimeout = d
		case "collation":
			mc.Collation = v
		case "charset":
			// go-sql-driver/mysql 的 charset 不是 MySQL 系统变量，按默认 utf8mb4_unicode_ci 握手即可。
		case "allowNativePasswords":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("参数 allowNativePasswords 无效: %w", err)
			}
			mc.AllowNativePasswords = b
		case "parseTime", "loc", "clientFoundRows", "multiStatements":
			// 由 ParseDSN 统一强制，忽略外部覆盖。
		default:
			if mc.Params == nil {
				mc.Params = map[string]string{}
			}
			mc.Params[k] = v
		}
	}
	return nil
}

// MapSSLModeToTLS 把安装向导或通用连接串里的 TLS 模式名转换成 go-sql-driver/mysql 的 tls 参数。
func MapSSLModeToTLS(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "disable", "false":
		return "false"
	case "prefer", "preferred":
		return "preferred"
	case "require", "skip-verify":
		return "skip-verify"
	case "verify-ca", "verify-full", "true":
		return "true"
	default:
		return mode
	}
}

// SQLDB 暴露底层 *sql.DB，供 goose 等基于 database/sql 的组件使用。
func (db *DB) SQLDB() *sql.DB {
	return db.DB.DB
}

// NewStub 返回仅用于路由与规范装配、不发起任何网络连接的占位句柄。
func NewStub() *DB {
	sqldb := sql.OpenDB(stubConnector{})
	return &DB{DB: bun.NewDB(sqldb, mysqldialect.New())}
}

type stubConnector struct{}

func (stubConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New("stub database connector")
}

func (stubConnector) Driver() driver.Driver { return mysql.MySQLDriver{} }

// Version 返回服务端版本串，用于启动日志与诊断。
func (db *DB) Version(ctx context.Context) (string, error) {
	var version string
	if err := db.NewRaw("SELECT VERSION()").Scan(ctx, &version); err != nil {
		return "", fmt.Errorf("查询数据库版本: %w", err)
	}
	return version, nil
}

// CurrentDatabase 返回当前连接的库名。
//
// 存在的意义是安全护栏：同一个数据库实例上往往还躺着别的项目库，库名
// 又常常只差一个后缀，一旦误连，迁移会破坏真实数据。启动时记录实际库名，
// 让误连在第一条日志就暴露。
func (db *DB) CurrentDatabase(ctx context.Context) (string, error) {
	var name string
	if err := db.NewRaw("SELECT DATABASE()").Scan(ctx, &name); err != nil {
		return "", fmt.Errorf("查询当前数据库名: %w", err)
	}
	return name, nil
}

// LogInfo 输出连接信息，便于确认连到了预期的库。
func (db *DB) LogInfo(ctx context.Context, logger *slog.Logger) {
	if logger == nil {
		return
	}
	name, err := db.CurrentDatabase(ctx)
	if err != nil {
		logger.Warn("无法读取当前数据库名", slog.Any("error", err))
		return
	}
	logger.Info("数据库已连接", slog.String("database", name))
}
