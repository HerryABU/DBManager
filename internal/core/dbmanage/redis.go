// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"fmt"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/redissrv"
)

// createRedis binds a connection to a logical Redis DB and optionally writes an initial string key.
func createRedis(ctx context.Context, req CreateRequest) (Outcome, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return Outcome{}, invalidf("name is required")
	}
	if req.RedisDB < 0 {
		return Outcome{}, invalidf("redis_db must be >= 0")
	}
	if req.TTL < 0 {
		return Outcome{}, invalidf("ttl must be >= 0")
	}
	conn := model.Connection{
		Name: name, Type: model.TypeRedis,
		Host: hostOr(req.Host, "127.0.0.1"), Port: portOr(req.Port, 6379),
		Password: req.Password, RedisDB: req.RedisDB, TLS: req.TLS,
	}
	if err := redissrv.Ping(ctx, conn); err != nil {
		return Outcome{}, fmt.Errorf("connect to Redis: %w", err)
	}
	var stmts []string
	if key := strings.TrimSpace(req.Key); key != "" {
		if err := redissrv.New(false).ApplyValueEdit(ctx, conn, redissrv.ValueEdit{
			Type: "string", Key: key, Value: req.Value, TTL: req.TTL,
		}); err != nil {
			return Outcome{}, fmt.Errorf("write initial key: %w", err)
		}
		stmt := "SET " + key + " " + req.Value
		if req.TTL > 0 {
			stmt += fmt.Sprintf(" EX %d", req.TTL)
		}
		stmts = append(stmts, stmt)
	}
	msg := fmt.Sprintf("已创建 Redis 连接（DB %d）", req.RedisDB)
	if len(stmts) > 0 {
		msg += " 并写入初始键值"
	}
	return Outcome{Connection: conn, Statements: stmts, Message: msg}, nil
}
