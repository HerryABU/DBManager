// SPDX-License-Identifier: AGPL-3.0-or-later

package sqlengine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

// Engine executes SQL across MySQL/MariaDB, PostgreSQL and SQLite.
type Engine struct {
	AllowMultiStatement bool
}

// Open creates a database/sql handle and verifies connectivity.
func Open(ctx context.Context, c model.Connection) (*sql.DB, error) {
	driver, dsn, err := DSN(c)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", driver, err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping %s: %w", c.Name, err)
	}
	return db, nil
}

// DSN maps a connection definition to a database/sql driver name and DSN.
func DSN(c model.Connection) (string, string, error) {
	switch c.Type {
	case model.TypeSQLite:
		dsn := c.FilePath
		if !strings.Contains(dsn, "?") {
			dsn += "?_pragma=busy_timeout(5000)"
		}
		return "sqlite", dsn, nil
	case model.TypeMySQL:
		port := c.Port
		if port == 0 {
			port = 3306
		}
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&timeout=5s",
			c.User, c.Password, c.Host, port, c.Database)
		if c.SSLMode != "" && c.SSLMode != "disable" {
			dsn += "&tls=true"
		}
		return "mysql", dsn, nil
	case model.TypePostgres:
		port := c.Port
		if port == 0 {
			port = 5432
		}
		sslMode := c.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}
		u := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(c.User, c.Password),
			Host:   fmt.Sprintf("%s:%d", c.Host, port),
			Path:   "/" + c.Database,
		}
		q := u.Query()
		q.Set("sslmode", sslMode)
		u.RawQuery = q.Encode()
		return "postgres", u.String(), nil
	default:
		return "", "", fmt.Errorf("unsupported SQL type: %s", c.Type)
	}
}

// SplitStatements splits SQL on semicolons outside quotes and comments.
func SplitStatements(sqlText string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	inLine, inBlock := false, false
	for i := 0; i < len(sqlText); i++ {
		ch := sqlText[i]
		next := byte(0)
		if i+1 < len(sqlText) {
			next = sqlText[i+1]
		}
		if inLine {
			cur.WriteByte(ch)
			if ch == '\n' {
				inLine = false
			}
			continue
		}
		if inBlock {
			cur.WriteByte(ch)
			if ch == '*' && next == '/' {
				cur.WriteByte(next)
				i++
				inBlock = false
			}
			continue
		}
		if quote != 0 {
			cur.WriteByte(ch)
			if ch == '\\' && quote != '"' && i+1 < len(sqlText) {
				i++
				cur.WriteByte(sqlText[i])
				continue
			}
			if ch == quote {
				if next == quote {
					cur.WriteByte(next)
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		if ch == '-' && next == '-' {
			inLine = true
			cur.WriteByte(ch)
			continue
		}
		if ch == '/' && next == '*' {
			inBlock = true
			cur.WriteByte(ch)
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
			cur.WriteByte(ch)
			continue
		}
		if ch == ';' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

var (
	reDangerous = regexp.MustCompile(`(?is)^\s*(DROP|TRUNCATE|ALTER|GRANT|REVOKE|FLUSH|SHUTDOWN|ATTACH|DETACH|VACUUM)\b`)
	reDelete    = regexp.MustCompile(`(?is)^\s*DELETE\b`)
	reUpdate    = regexp.MustCompile(`(?is)^\s*UPDATE\b`)
	reWhere     = regexp.MustCompile(`(?is)\bWHERE\b`)
	reRead      = regexp.MustCompile(`(?is)^\s*(SELECT|WITH|SHOW|PRAGMA|EXPLAIN|DESCRIBE|DESC|VALUES)\b`)
)

// IsDangerous reports whether a statement may destroy data or schema.
func IsDangerous(stmt string) bool {
	s := stripLeadingComments(stmt)
	if reDangerous.MatchString(s) {
		return true
	}
	if (reDelete.MatchString(s) || reUpdate.MatchString(s)) && !reWhere.MatchString(s) {
		return true
	}
	return false
}

func stripLeadingComments(s string) string {
	for {
		t := strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(t, "--"):
			if i := strings.IndexByte(t, '\n'); i >= 0 {
				s = t[i+1:]
				continue
			}
			return ""
		case strings.HasPrefix(t, "/*"):
			if i := strings.Index(t, "*/"); i >= 0 {
				s = t[i+2:]
				continue
			}
			return ""
		default:
			return t
		}
	}
}

// Query executes one or more SQL statements and returns normalized results.
func (e *Engine) Query(ctx context.Context, db *sql.DB, sqlText string, multi bool) ([]model.QueryResult, error) {
	stmts := SplitStatements(sqlText)
	if len(stmts) == 0 {
		return nil, errors.New("empty SQL")
	}
	if len(stmts) > 1 && !(e.AllowMultiStatement && multi) {
		return nil, errors.New("multiple statements are disabled (enable allow_multi_statement and pass multi)")
	}
	results := make([]model.QueryResult, 0, len(stmts))
	for _, stmt := range stmts {
		res, err := execOne(ctx, db, stmt)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", stmt, err)
		}
		results = append(results, res)
	}
	return results, nil
}

func execOne(ctx context.Context, db *sql.DB, stmt string, args ...any) (model.QueryResult, error) {
	start := time.Now()
	res := model.QueryResult{Statement: stmt}
	readable := reRead.MatchString(stripLeadingComments(stmt)) || strings.Contains(strings.ToUpper(stmt), "RETURNING")

	if !readable {
		r, err := db.ExecContext(ctx, stmt, args...)
		if err != nil {
			return res, err
		}
		if affected, err := r.RowsAffected(); err == nil {
			res.Affected = affected
		}
		res.DurationMs = float64(time.Since(start).Microseconds()) / 1000
		return res, nil
	}

	rows, err := db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return res, err
	}
	res.Columns = cols
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return res, err
		}
		row := make([]any, len(cols))
		for i, v := range vals {
			row[i] = normalizeValue(v)
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	res.Affected = int64(len(res.Rows))
	res.DurationMs = float64(time.Since(start).Microseconds()) / 1000
	return res, nil
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	default:
		return v
	}
}

func quoteIdent(ident, quote string) string {
	return quote + strings.ReplaceAll(ident, quote, quote+quote) + quote
}

func identQuoter(typ string) string {
	if typ == model.TypeMySQL {
		return "`"
	}
	return `"`
}

// QuoteIdent safely quotes an identifier for the given SQL dialect.
func QuoteIdent(typ, ident string) string {
	return quoteIdent(ident, identQuoter(typ))
}
