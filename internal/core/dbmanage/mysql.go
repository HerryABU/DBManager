// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// createMySQL creates a database on a MySQL/MariaDB server and optionally a granted user.
func createMySQL(ctx context.Context, req CreateRequest) (Outcome, error) {
	name := strings.TrimSpace(req.Name)
	if err := validateDBName(name, 64); err != nil {
		return Outcome{}, err
	}
	server := model.Connection{
		Type: model.TypeMySQL, Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 3306),
		User: strings.TrimSpace(req.User), Password: req.Password,
		Database: strings.TrimSpace(req.Database), SSLMode: req.SSLMode,
	}
	if server.User == "" {
		return Outcome{}, invalidf("user is required")
	}
	admin, err := sqlengine.Open(ctx, server)
	if err != nil {
		return Outcome{}, fmt.Errorf("connect to MySQL server: %w", err)
	}
	defer admin.Close()

	var dummy int
	err = admin.QueryRowContext(ctx, "SELECT 1 FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?", name).Scan(&dummy)
	if err == nil {
		return Outcome{}, existsf("MySQL database %q already exists", name)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Outcome{}, fmt.Errorf("check database: %w", err)
	}

	createDB := "CREATE DATABASE " + quoteMySQLIdent(name) + " CHARACTER SET utf8mb4"
	var stmts []string
	conn := model.Connection{
		Name: name, Type: model.TypeMySQL, Host: server.Host, Port: server.Port,
		Database: name, SSLMode: server.SSLMode,
	}
	if req.CreateUser {
		user := strings.TrimSpace(req.NewUser)
		if err := validateMySQLUser(user); err != nil {
			return Outcome{}, err
		}
		if err := validatePassword(req.NewPassword); err != nil {
			return Outcome{}, err
		}
		createUser := fmt.Sprintf("CREATE USER %s@'%%' IDENTIFIED BY %s",
			quoteMySQLLiteral(user), quoteMySQLLiteral(req.NewPassword))
		if _, err := admin.ExecContext(ctx, createUser); err != nil {
			if isAlreadyExistsErr(err) {
				return Outcome{}, existsf("MySQL user %q already exists", user)
			}
			return Outcome{}, fmt.Errorf("create MySQL user: %w", err)
		}
		stmts = append(stmts, createUser)
		if _, err := admin.ExecContext(ctx, createDB); err != nil {
			return Outcome{}, fmt.Errorf("create MySQL database: %w", err)
		}
		stmts = append(stmts, createDB)
		grant := fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO %s@'%%'",
			quoteMySQLIdent(name), quoteMySQLLiteral(user))
		if _, err := admin.ExecContext(ctx, grant); err != nil {
			return Outcome{}, fmt.Errorf("grant privileges: %w", err)
		}
		stmts = append(stmts, grant)
		conn.User, conn.Password = user, req.NewPassword
	} else {
		if _, err := admin.ExecContext(ctx, createDB); err != nil {
			return Outcome{}, fmt.Errorf("create MySQL database: %w", err)
		}
		stmts = append(stmts, createDB)
		conn.User, conn.Password = server.User, server.Password
	}
	return Outcome{Connection: conn, Statements: stmts, Message: "已创建 MySQL 数据库 " + name}, nil
}
