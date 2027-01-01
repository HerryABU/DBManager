// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/redissrv"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// InspectOptions bounds automatic database content lookup and supplies saved credentials.
type InspectOptions struct {
	MaxDatabases int
	MaxTables    int
	MaxRows      int
	Connections  []model.Connection
}

// Inspect automatically connects to discovered databases and lists tables with row previews.
func Inspect(ctx context.Context, dbs []Database, opt InspectOptions) []DatabaseContent {
	maxDB := opt.MaxDatabases
	if maxDB <= 0 {
		maxDB = 16
	}
	maxTables := opt.MaxTables
	if maxTables <= 0 {
		maxTables = 15
	}
	maxRows := opt.MaxRows
	if maxRows <= 0 {
		maxRows = 20
	}
	selected := interleaveDatabases(dbs, maxDB)
	out := make([]DatabaseContent, 0, len(selected))
	for _, db := range selected {
		if len(out) >= maxDB {
			break
		}
		item := DatabaseContent{Database: db.Name, Type: db.Type, Tables: []TableContent{}}
		runCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		switch db.Type {
		case "sqlite":
			inspectSQLite(runCtx, db, &item, maxTables, maxRows)
		case "mysql", "mariadb":
			inspectSQLServer(runCtx, db, opt.Connections, &item, maxTables, maxRows, "SHOW DATABASES")
		case "postgres":
			inspectSQLServer(runCtx, db, opt.Connections, &item, maxTables, maxRows,
				"SELECT datname FROM pg_database WHERE datistemplate = false")
		case "redis":
			inspectRedis(runCtx, db, opt.Connections, &item, maxRows)
		default:
			item.Error = "unsupported database type: " + db.Type
		}
		cancel()
		out = append(out, item)
	}
	return out
}

func inspectSQLite(ctx context.Context, db Database, item *DatabaseContent, maxTables, maxRows int) {
	if db.Path == "" {
		item.Error = "missing file path"
		return
	}
	c := model.Connection{Type: model.TypeSQLite, FilePath: db.Path}
	conn, err := sqlengine.Open(ctx, c)
	if err != nil {
		item.Error = err.Error()
		return
	}
	defer conn.Close()
	tables, err := sqlengine.Tables(ctx, conn, c, "main")
	if err != nil {
		item.Error = err.Error()
		return
	}
	for i, t := range tables {
		if i >= maxTables {
			break
		}
		rows, err := sqlengine.Rows(ctx, conn, c, "main", t.Name, maxRows, 0)
		if err != nil {
			continue
		}
		item.Tables = append(item.Tables, TableContent{
			Name: t.Name, Columns: rows.Columns, Rows: rows.Rows, Count: int64(len(rows.Rows)),
		})
	}
}

func inspectSQLServer(ctx context.Context, db Database, conns []model.Connection, item *DatabaseContent, maxTables, maxRows int, listDBQuery string) {
	c, ok := pickConnection(conns, db)
	if !ok {
		item.CredentialsNeeded = true
		item.Error = "no saved credentials for this database service"
		return
	}
	conn, err := sqlengine.Open(ctx, c)
	if err != nil {
		item.CredentialsNeeded = true
		item.Error = err.Error()
		return
	}
	defer conn.Close()
	// Automatically execute database discovery query.
	res, err := conn.QueryContext(ctx, listDBQuery)
	if err != nil {
		item.Error = err.Error()
		return
	}
	var names []string
	for res.Next() {
		var name string
		if err := res.Scan(&name); err == nil {
			names = append(names, name)
		}
	}
	_ = res.Close()
	if db.Name != "" && !strings.HasPrefix(db.Name, "oid:") {
		names = []string{db.Name}
	}
	for _, name := range names {
		if len(item.Tables) >= maxTables {
			break
		}
		tables, err := sqlengine.Tables(ctx, conn, c, name)
		if err != nil {
			continue
		}
		for _, t := range tables {
			if len(item.Tables) >= maxTables {
				break
			}
			q := fmt.Sprintf("SELECT * FROM %s LIMIT %d", sqlengine.QuoteTable(c, name, t.Name), maxRows)
			r, err := (&sqlengine.Engine{}).Query(ctx, conn, q, false)
			if err != nil || len(r) == 0 {
				continue
			}
			item.Tables = append(item.Tables, TableContent{
				Name: name + "." + t.Name, Columns: r[0].Columns, Rows: r[0].Rows, Count: int64(len(r[0].Rows)),
			})
		}
	}
}

func inspectRedis(ctx context.Context, db Database, conns []model.Connection, item *DatabaseContent, maxRows int) {
	c, ok := pickConnection(conns, db)
	if !ok {
		item.CredentialsNeeded = true
		item.Error = "no saved credentials for Redis"
		return
	}
	svc := redissrv.New(false)
	keys, _, err := svc.Keys(ctx, c, 0, "*", int64(maxRows))
	if err != nil {
		item.CredentialsNeeded = true
		item.Error = err.Error()
		return
	}
	for _, k := range keys {
		v, err := svc.GetValue(ctx, c, k.Key, 10)
		if err != nil {
			continue
		}
		val := v.Value
		if val == "" && len(v.Items) > 0 {
			val = strings.Join(v.Items, ", ")
		}
		item.Tables = append(item.Tables, TableContent{
			Name: k.Key, Columns: []string{"type", "ttl", "value"},
			Rows: [][]any{{k.Type, k.TTL, val}}, Count: 1,
		})
	}
}

func pickConnection(conns []model.Connection, db Database) (model.Connection, bool) {
	compatible := func(c model.Connection) bool {
		if c.Type == "redis" || db.Type == "redis" {
			return c.Type == "redis" && db.Type == "redis"
		}
		if db.Type == "mysql" || db.Type == "mariadb" {
			return c.Type == "mysql" || c.Type == "mariadb"
		}
		return c.Type == db.Type
	}
	hostOK := func(c model.Connection) bool {
		return db.Host == "" || db.Host == "127.0.0.1" || db.Host == "localhost" ||
			strings.EqualFold(c.Host, db.Host)
	}
	if db.Port > 0 {
		for _, c := range conns {
			if compatible(c) && c.Port == db.Port && hostOK(c) {
				return c, true
			}
		}
		return model.Connection{}, false
	}
	for _, c := range conns {
		if compatible(c) {
			return c, true
		}
	}
	return model.Connection{}, false
}

// interleaveDatabases selects databases round-robin across server instances
// so a large instance cannot crowd out others under the inspection cap.
func interleaveDatabases(dbs []Database, limit int) []Database {
	if limit <= 0 {
		return nil
	}
	groups := map[string][]Database{}
	keys := []string{}
	for _, db := range dbs {
		key := fmt.Sprintf("%s|%s|%d", db.Type, db.Host, db.Port)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], db)
	}
	pos := make(map[string]int, len(keys))
	out := make([]Database, 0, minInt(len(dbs), limit))
	for len(out) < limit {
		added := false
		for _, k := range keys {
			if pos[k] >= len(groups[k]) {
				continue
			}
			out = append(out, groups[k][pos[k]])
			pos[k]++
			added = true
			if len(out) >= limit {
				break
			}
		}
		if !added {
			break
		}
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
