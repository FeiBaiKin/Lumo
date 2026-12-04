package database_test

import (
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/FeiBaiKin/lumo/internal/config"
	"github.com/FeiBaiKin/lumo/internal/database"
)

func TestParseDSN(t *testing.T) {
	cases := []struct {
		name      string
		dsn       string
		wantAddr  string
		wantDB    string
		wantUser  string
		wantPass  string
		wantTLS   string
		wantError bool
	}{
		{
			name:     "标准 mysql URL",
			dsn:      "mysql://lumo:p%40ss%3Aw%2Frd@127.0.0.1:3306/lumo?tls=false",
			wantAddr: "127.0.0.1:3306", wantDB: "lumo", wantUser: "lumo", wantPass: "p@ss:w/rd", wantTLS: "false",
		},
		{
			name:     "mariadb 协议与 sslmode 映射",
			dsn:      "mariadb://root:secret@db.internal/lumo_prod?sslmode=require",
			wantAddr: "db.internal:3306", wantDB: "lumo_prod", wantUser: "root", wantPass: "secret", wantTLS: "skip-verify",
		},
		{
			name:     "原生 go-sql-driver DSN",
			dsn:      "lumo:secret@tcp(127.0.0.1:3307)/lumo_dev?tls=preferred",
			wantAddr: "127.0.0.1:3307", wantDB: "lumo_dev", wantUser: "lumo", wantPass: "secret", wantTLS: "preferred",
		},
		{
			name:      "拒绝 postgres 协议",
			dsn:       "postgres://user:pass@127.0.0.1:5432/lumo",
			wantError: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mc, err := database.ParseDSN(c.dsn)
			if c.wantError {
				if err == nil {
					t.Fatalf("应当报错，却解析成功: %+v", mc)
				}
				return
			}
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if mc.Addr != c.wantAddr || mc.DBName != c.wantDB || mc.User != c.wantUser ||
				mc.Passwd != c.wantPass || mc.TLSConfig != c.wantTLS {
				t.Fatalf("得到 addr=%q db=%q user=%q pass=%q tls=%q",
					mc.Addr, mc.DBName, mc.User, mc.Passwd, mc.TLSConfig)
			}
			if !mc.ParseTime || !mc.ClientFoundRows || mc.MultiStatements {
				t.Fatalf("关键连接参数未按预期固定: parseTime=%v clientFoundRows=%v multiStatements=%v",
					mc.ParseTime, mc.ClientFoundRows, mc.MultiStatements)
			}
			if mc.Params["time_zone"] != "'+00:00'" {
				t.Fatalf("time_zone 应为 '+00:00'，实际 %q", mc.Params["time_zone"])
			}
		})
	}
}

func TestRedactDSN(t *testing.T) {
	if got := config.RedactDSN("mysql://lumo:secret@127.0.0.1:3306/lumo?tls=false"); got != "mysql://lumo:xxxxx@127.0.0.1:3306/lumo?tls=false" {
		t.Fatalf("URL 脱敏结果不对: %q", got)
	}
	if got := config.RedactDSN("lumo:secret@tcp(127.0.0.1:3306)/lumo"); got == "" || got == "lumo:secret@tcp(127.0.0.1:3306)/lumo" {
		t.Fatalf("原生 DSN 未脱敏: %q", got)
	}
}

func TestAsConstraintViolation(t *testing.T) {
	cases := []struct {
		name           string
		err            error
		wantCode       string
		wantConstraint string
	}{
		{
			name:           "MySQL 8 唯一冲突",
			err:            &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'post-hello' for key 'posts.posts_slug_key'"},
			wantCode:       database.CodeUniqueViolation,
			wantConstraint: "posts_slug_key",
		},
		{
			name:           "MariaDB 唯一冲突",
			err:            &mysql.MySQLError{Number: 1062, Message: "Duplicate entry '0-tech' for key 'categories_sibling_name_key'"},
			wantCode:       database.CodeUniqueViolation,
			wantConstraint: "categories_sibling_name_key",
		},
		{
			name:           "外键冲突 1451",
			err:            &mysql.MySQLError{Number: 1451, Message: "Cannot delete or update a parent row: a foreign key constraint fails (`lumo`.`posts`, CONSTRAINT `posts_author_fkey` FOREIGN KEY (`author_id`) REFERENCES `users` (`id`))"},
			wantCode:       database.CodeForeignKeyViolation,
			wantConstraint: "posts_author_fkey",
		},
		{
			name:           "MySQL 8 CHECK 冲突 3819",
			err:            &mysql.MySQLError{Number: 3819, Message: "Check constraint 'posts_title_length' is violated."},
			wantCode:       database.CodeCheckViolation,
			wantConstraint: "posts_title_length",
		},
		{
			name:           "MariaDB CHECK 冲突 4025",
			err:            &mysql.MySQLError{Number: 4025, Message: "CONSTRAINT `posts_title_length` failed for `lumo`.`posts`"},
			wantCode:       database.CodeCheckViolation,
			wantConstraint: "posts_title_length",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, ok := database.AsConstraintViolation(c.err)
			if !ok {
				t.Fatalf("应当识别为约束冲突: %v", c.err)
			}
			if v.Code != c.wantCode || v.Constraint != c.wantConstraint {
				t.Fatalf("得到 (%q, %q)，应为 (%q, %q)", v.Code, v.Constraint, c.wantCode, c.wantConstraint)
			}
		})
	}
}
