// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/redissrv"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// PasswordRequest asks to change a database account password.
type PasswordRequest struct {
	Type         string `json:"type"`
	ConnectionID string `json:"connection_id,omitempty"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	User         string `json:"user,omitempty"`     // existing account used to connect (admin)
	Password     string `json:"password,omitempty"` // current password of User
	Database     string `json:"database,omitempty"`
	SSLMode      string `json:"ssl_mode,omitempty"`
	TLS          bool   `json:"tls,omitempty"`
	RedisDB      int    `json:"redis_db,omitempty"`
	TargetUser   string `json:"target_user,omitempty"` // account whose password changes (defaults to User / default)
	TargetHost   string `json:"target_host,omitempty"` // MySQL account host (optional, auto-resolved)
	NewPassword  string `json:"new_password"`
}

// PasswordOutcome reports the password change result. Statements never include plaintext passwords.
type PasswordOutcome struct {
	Type       string   `json:"type"`
	User       string   `json:"user"`
	Host       string   `json:"host,omitempty"`
	Statements []string `json:"statements"`
	Message    string   `json:"message"`
}

// ChangePassword changes a database account password for MySQL/MariaDB, PostgreSQL or Redis.
func ChangePassword(ctx context.Context, req PasswordRequest) (PasswordOutcome, error) {
	if err := validatePassword(req.NewPassword); err != nil {
		return PasswordOutcome{}, err
	}
	switch req.Type {
	case model.TypeMySQL:
		return changeMySQLPassword(ctx, req)
	case model.TypePostgres:
		return changePostgresPassword(ctx, req)
	case model.TypeRedis:
		return changeRedisPassword(ctx, req)
	case model.TypeSQLite:
		return PasswordOutcome{}, invalidf("SQLite does not support passwords")
	default:
		return PasswordOutcome{}, invalidf("unsupported type %q", req.Type)
	}
}

func changeMySQLPassword(ctx context.Context, req PasswordRequest) (PasswordOutcome, error) {
	server := model.Connection{
		Type: model.TypeMySQL, Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 3306),
		User: strings.TrimSpace(req.User), Password: req.Password,
		Database: strings.TrimSpace(req.Database), SSLMode: req.SSLMode,
	}
	if server.User == "" {
		return PasswordOutcome{}, invalidf("user is required")
	}
	target := strings.TrimSpace(req.TargetUser)
	if target == "" {
		target = server.User
	}
	if err := validateMySQLUser(target); err != nil {
		return PasswordOutcome{}, err
	}
	admin, err := sqlengine.Open(ctx, server)
	if err != nil {
		return PasswordOutcome{}, fmt.Errorf("connect to MySQL server: %w", err)
	}
	defer admin.Close()

	host := strings.TrimSpace(req.TargetHost)
	if host == "" {
		host, err = resolveMySQLHost(ctx, admin, server.User, target)
		if err != nil {
			return PasswordOutcome{}, err
		}
	}
	stmt := fmt.Sprintf("ALTER USER %s@%s IDENTIFIED BY %s",
		quoteMySQLLiteral(target), quoteMySQLLiteral(host), quoteMySQLLiteral(req.NewPassword))
	if _, err := admin.ExecContext(ctx, stmt); err != nil {
		return PasswordOutcome{}, fmt.Errorf("change MySQL password: %w", err)
	}
	msg := fmt.Sprintf("已修改 MySQL 用户 %s@%s 的密码", target, host)
	if target == server.User {
		if warn := verifySQLPassword(ctx, server, model.TypeMySQL, target, req.NewPassword); warn != "" {
			msg += "（" + warn + "）"
		}
	}
	return PasswordOutcome{
		Type: model.TypeMySQL, User: target, Host: host,
		Statements: []string{fmt.Sprintf("ALTER USER %s@%s IDENTIFIED BY <redacted>", quoteMySQLLiteral(target), quoteMySQLLiteral(host))},
		Message:    msg,
	}, nil
}

// resolveMySQLHost determines the account host for target: CURRENT_USER() for the
// connected account, otherwise the account row in mysql.user.
func resolveMySQLHost(ctx context.Context, db *sql.DB, loginUser, target string) (string, error) {
	if target == loginUser {
		var cu string
		if err := db.QueryRowContext(ctx, "SELECT CURRENT_USER()").Scan(&cu); err == nil && cu != "" {
			if i := strings.LastIndex(cu, "@"); i >= 0 && i+1 < len(cu) {
				return cu[i+1:], nil
			}
		}
	}
	var host string
	err := db.QueryRowContext(ctx,
		"SELECT Host FROM mysql.user WHERE User = ? ORDER BY CASE WHEN Host = '%' THEN 0 ELSE 1 END, Host LIMIT 1",
		target).Scan(&host)
	if errors.Is(err, sql.ErrNoRows) {
		return "", invalidf("MySQL user %q not found", target)
	}
	if err != nil {
		if target == loginUser {
			return "", fmt.Errorf("resolve MySQL account host: %w", err)
		}
		return "%", nil
	}
	return host, nil
}

func changePostgresPassword(ctx context.Context, req PasswordRequest) (PasswordOutcome, error) {
	server := model.Connection{
		Type: model.TypePostgres, Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 5432),
		User: strings.TrimSpace(req.User), Password: req.Password,
		Database: strings.TrimSpace(req.Database), SSLMode: req.SSLMode,
	}
	if server.Database == "" {
		server.Database = "postgres"
	}
	if server.User == "" {
		return PasswordOutcome{}, invalidf("user is required")
	}
	target := strings.TrimSpace(req.TargetUser)
	if target == "" {
		target = server.User
	}
	if err := validatePGUser(target); err != nil {
		return PasswordOutcome{}, err
	}
	admin, err := sqlengine.Open(ctx, server)
	if err != nil {
		return PasswordOutcome{}, fmt.Errorf("connect to PostgreSQL server: %w", err)
	}
	defer admin.Close()

	var dummy int
	err = admin.QueryRowContext(ctx, "SELECT 1 FROM pg_roles WHERE rolname = $1", target).Scan(&dummy)
	if errors.Is(err, sql.ErrNoRows) {
		return PasswordOutcome{}, invalidf("PostgreSQL role %q not found", target)
	}
	if err != nil {
		return PasswordOutcome{}, fmt.Errorf("check role: %w", err)
	}
	stmt := "ALTER ROLE " + quoteIdent(target) + " WITH PASSWORD " + quoteLiteral(req.NewPassword)
	if _, err := admin.ExecContext(ctx, stmt); err != nil {
		return PasswordOutcome{}, fmt.Errorf("change PostgreSQL password: %w", err)
	}
	msg := fmt.Sprintf("已修改 PostgreSQL 角色 %s 的密码", target)
	if target == server.User {
		if warn := verifySQLPassword(ctx, server, model.TypePostgres, target, req.NewPassword); warn != "" {
			msg += "（" + warn + "）"
		}
	}
	return PasswordOutcome{
		Type: model.TypePostgres, User: target,
		Statements: []string{"ALTER ROLE " + quoteIdent(target) + " WITH PASSWORD <redacted>"},
		Message:    msg,
	}, nil
}

// verifySQLPassword does a best-effort reconnect with the new password and returns a warning text on failure.
func verifySQLPassword(ctx context.Context, server model.Connection, typ, user, newPassword string) string {
	vc := server
	vc.Type = typ
	vc.User = user
	vc.Password = newPassword
	db, err := sqlengine.Open(ctx, vc)
	if err != nil {
		return "新密码连接验证失败，请检查账号 host 限制: " + err.Error()
	}
	_ = db.Close()
	return ""
}

func changeRedisPassword(ctx context.Context, req PasswordRequest) (PasswordOutcome, error) {
	conn := model.Connection{
		Type: model.TypeRedis, Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 6379),
		Password: req.Password, RedisDB: req.RedisDB, TLS: req.TLS,
	}
	client, err := redissrv.Client(conn)
	if err != nil {
		return PasswordOutcome{}, fmt.Errorf("create Redis client: %w", err)
	}
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		return PasswordOutcome{}, fmt.Errorf("connect to Redis: %w", err)
	}
	target := strings.TrimSpace(req.TargetUser)
	if target == "" || strings.EqualFold(target, "default") {
		if err := client.Do(ctx, "CONFIG", "SET", "requirepass", req.NewPassword).Err(); err != nil {
			return PasswordOutcome{}, fmt.Errorf("change Redis requirepass: %w", err)
		}
		return PasswordOutcome{
			Type: model.TypeRedis, User: "default",
			Statements: []string{"CONFIG SET requirepass <redacted>"},
			Message:    "已修改 Redis requirepass 密码",
		}, nil
	}
	if err := client.Do(ctx, "ACL", "SETUSER", target, ">"+req.NewPassword).Err(); err != nil {
		return PasswordOutcome{}, fmt.Errorf("change Redis ACL user password: %w", err)
	}
	return PasswordOutcome{
		Type: model.TypeRedis, User: target,
		Statements: []string{"ACL SETUSER " + target + " ><redacted>"},
		Message:    "已修改 Redis 用户 " + target + " 的密码",
	}, nil
}
