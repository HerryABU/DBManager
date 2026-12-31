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

// createPostgres creates a PostgreSQL database and optionally an owning login role.
func createPostgres(ctx context.Context, req CreateRequest) (Outcome, error) {
	name := strings.TrimSpace(req.Name)
	if err := validateDBName(name, 63); err != nil {
		return Outcome{}, err
	}
	server := model.Connection{
		Type: model.TypePostgres, Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 5432),
		User: strings.TrimSpace(req.User), Password: req.Password,
		Database: strings.TrimSpace(req.Database), SSLMode: req.SSLMode,
	}
	if server.Database == "" {
		server.Database = "postgres"
	}
	if server.User == "" {
		return Outcome{}, invalidf("user is required")
	}
	admin, err := sqlengine.Open(ctx, server)
	if err != nil {
		return Outcome{}, fmt.Errorf("connect to PostgreSQL server: %w", err)
	}
	defer admin.Close()

	var dummy int
	err = admin.QueryRowContext(ctx, "SELECT 1 FROM pg_database WHERE datname = $1", name).Scan(&dummy)
	if err == nil {
		return Outcome{}, existsf("PostgreSQL database %q already exists", name)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Outcome{}, fmt.Errorf("check database: %w", err)
	}

	createDB := "CREATE DATABASE " + quoteIdent(name)
	var stmts []string
	conn := model.Connection{
		Name: name, Type: model.TypePostgres, Host: server.Host, Port: server.Port,
		Database: name, SSLMode: server.SSLMode,
	}
	if req.CreateUser {
		user := strings.TrimSpace(req.NewUser)
		if err := validatePGUser(user); err != nil {
			return Outcome{}, err
		}
		if err := validatePassword(req.NewPassword); err != nil {
			return Outcome{}, err
		}
		err = admin.QueryRowContext(ctx, "SELECT 1 FROM pg_roles WHERE rolname = $1", user).Scan(&dummy)
		if err == nil {
			return Outcome{}, existsf("PostgreSQL role %q already exists", user)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Outcome{}, fmt.Errorf("check role: %w", err)
		}
		createRole := "CREATE ROLE " + quoteIdent(user) + " LOGIN PASSWORD " + quoteLiteral(req.NewPassword)
		if _, err := admin.ExecContext(ctx, createRole); err != nil {
			return Outcome{}, fmt.Errorf("create PostgreSQL role: %w", err)
		}
		stmts = append(stmts, createRole)
		if _, err := admin.ExecContext(ctx, createDB); err != nil {
			return Outcome{}, fmt.Errorf("create PostgreSQL database: %w", err)
		}
		stmts = append(stmts, createDB)
		owner := "ALTER DATABASE " + quoteIdent(name) + " OWNER TO " + quoteIdent(user)
		if _, err := admin.ExecContext(ctx, owner); err != nil {
			return Outcome{}, fmt.Errorf("assign database owner: %w", err)
		}
		stmts = append(stmts, owner)
		conn.User, conn.Password = user, req.NewPassword
	} else {
		if _, err := admin.ExecContext(ctx, createDB); err != nil {
			return Outcome{}, fmt.Errorf("create PostgreSQL database: %w", err)
		}
		stmts = append(stmts, createDB)
		conn.User, conn.Password = server.User, server.Password
	}
	return Outcome{Connection: conn, Statements: stmts, Message: "已创建 PostgreSQL 数据库 " + name}, nil
}
