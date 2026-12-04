package database

import (
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// MySQL / MariaDB 约束冲突错误码（抽象为统一常量供业务层判别）。
const (
	CodeUniqueViolation     = "1062"
	CodeForeignKeyViolation = "1451"
	CodeCheckViolation      = "3819"
)

// MySQL / MariaDB 底层错误编号。
const (
	errCodeDupEntry        uint16 = 1062
	errCodeLockWaitTimeout uint16 = 1205
	errCodeLockDeadlock    uint16 = 1213
	errCodeRowReferenced   uint16 = 1451
	errCodeNoReferencedRow uint16 = 1452
	errCodeMySQLCheck      uint16 = 3819 // MySQL 8+
	errCodeMariaDBCheck    uint16 = 4025 // MariaDB 10.2+
)

// ConstraintViolation 描述一次约束冲突：归类后的错误码与触发的约束名。
//
// 约束名来自迁移里的显式命名，业务层据此把「哪个唯一键冲突了」翻译成具体错误，
// 而不是笼统的「已存在」。
type ConstraintViolation struct {
	Code       string
	Constraint string
}

// AsConstraintViolation 从错误链中提取 MySQL / MariaDB 的唯一、外键或检查约束冲突。
func AsConstraintViolation(err error) (*ConstraintViolation, bool) {
	if err == nil {
		return nil, false
	}
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		switch myErr.Number {
		case errCodeDupEntry:
			return &ConstraintViolation{
				Code:       CodeUniqueViolation,
				Constraint: parseDupKeyName(myErr.Message),
			}, true
		case errCodeRowReferenced, errCodeNoReferencedRow:
			return &ConstraintViolation{
				Code:       CodeForeignKeyViolation,
				Constraint: parseFKName(myErr.Message),
			}, true
		case errCodeMySQLCheck, errCodeMariaDBCheck:
			return &ConstraintViolation{
				Code:       CodeCheckViolation,
				Constraint: parseCheckName(myErr.Message),
			}, true
		}
		return nil, false
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "Error 1062"):
		return &ConstraintViolation{Code: CodeUniqueViolation, Constraint: parseDupKeyName(msg)}, true
	case strings.Contains(msg, "Error 1451"), strings.Contains(msg, "Error 1452"):
		return &ConstraintViolation{Code: CodeForeignKeyViolation, Constraint: parseFKName(msg)}, true
	case strings.Contains(msg, "Error 3819"), strings.Contains(msg, "Error 4025"):
		return &ConstraintViolation{Code: CodeCheckViolation, Constraint: parseCheckName(msg)}, true
	}
	return nil, false
}

// IsUniqueViolation 报告 err 是否为唯一约束冲突。
func IsUniqueViolation(err error) bool {
	v, ok := AsConstraintViolation(err)
	return ok && v.Code == CodeUniqueViolation
}

// IsDeadlock 报告 err 是否为 InnoDB 死锁或锁等待超时，可供原子操作重试。
func IsDeadlock(err error) bool {
	if err == nil {
		return false
	}
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == errCodeLockDeadlock || myErr.Number == errCodeLockWaitTimeout
	}
	return false
}

// parseDupKeyName 从 "Duplicate entry '...' for key 'table.idx'" 提取索引名。
func parseDupKeyName(msg string) string {
	const marker = "for key '"
	idx := strings.LastIndex(msg, marker)
	if idx < 0 {
		return ""
	}
	rest := msg[idx+len(marker):]
	name, _, ok := strings.Cut(rest, "'")
	if !ok {
		return ""
	}
	// MySQL 8 会带表名前缀（如 posts.posts_slug_key），MariaDB 只有索引名。
	if _, after, hasDot := strings.Cut(name, "."); hasDot {
		return after
	}
	return name
}

// parseFKName 从外键报错的 "CONSTRAINT `name` FOREIGN KEY" 中提取约束名。
func parseFKName(msg string) string {
	const marker = "CONSTRAINT `"
	idx := strings.Index(msg, marker)
	if idx < 0 {
		return ""
	}
	rest := msg[idx+len(marker):]
	name, _, ok := strings.Cut(rest, "`")
	if !ok {
		return ""
	}
	return name
}

// parseCheckName 同时兼容 MySQL 8（Check constraint 'name' is violated.）
// 与 MariaDB（CONSTRAINT `name` failed for ...）。
func parseCheckName(msg string) string {
	if _, after, ok := strings.Cut(msg, "Check constraint '"); ok {
		if name, _, found := strings.Cut(after, "'"); found {
			return name
		}
	}
	if _, after, ok := strings.Cut(msg, "CONSTRAINT `"); ok {
		if name, _, found := strings.Cut(after, "`"); found {
			if _, short, hasDot := strings.Cut(name, "."); hasDot {
				return short
			}
			return name
		}
	}
	return ""
}
