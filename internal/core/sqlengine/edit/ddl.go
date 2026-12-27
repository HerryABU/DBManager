// SPDX-License-Identifier: AGPL-3.0-or-later

package edit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// ColumnDef describes a column in CREATE TABLE or ADD COLUMN.
type ColumnDef struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default,omitempty"`
	PK       bool   `json:"pk"`
}

// IndexDef describes an index to create.
type IndexDef struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

// DDLEditor performs dialect-aware schema changes with quoted identifiers.
type DDLEditor struct{}

var validTypeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ ]*(\([0-9, ]+\))?(\[\])?$`)

// CreateTable creates a table with the given columns and optional primary key.
func (DDLEditor) CreateTable(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, cols []ColumnDef) error {
	if table == "" || len(cols) == 0 {
		return errors.New("table name and at least one column are required")
	}
	parts := make([]string, 0, len(cols)+1)
	var pkCols []string
	inlinePK := false
	if c.Type == model.TypeSQLite {
		for _, col := range cols {
			if col.PK {
				pkCols = append(pkCols, col.Name)
			}
		}
		inlinePK = len(pkCols) == 1 && strings.Contains(strings.ToUpper(cols[pkIndex(cols, pkCols[0])].Type), "INT")
	}
	for _, col := range cols {
		def, err := columnDefinition(c, col, inlinePK && col.PK)
		if err != nil {
			return err
		}
		parts = append(parts, def)
	}
	if !inlinePK {
		for _, col := range cols {
			if col.PK {
				pkCols = append(pkCols, col.Name)
			}
		}
	}
	if !inlinePK && len(pkCols) > 0 {
		quoted := make([]string, len(pkCols))
		for i, name := range pkCols {
			quoted[i] = sqlengine.QuoteIdent(c.Type, name)
		}
		parts = append(parts, "PRIMARY KEY ("+strings.Join(quoted, ", ")+")")
	}
	q := fmt.Sprintf("CREATE TABLE %s (%s)", sqlengine.QuoteTable(c, schema, table), strings.Join(parts, ", "))
	_, err := db.ExecContext(ctx, q)
	return err
}

func pkIndex(cols []ColumnDef, name string) int {
	for i, col := range cols {
		if col.Name == name {
			return i
		}
	}
	return 0
}

// DropTable removes a table.
func (DDLEditor) DropTable(ctx context.Context, db *sql.DB, c model.Connection, schema, table string) error {
	_, err := db.ExecContext(ctx, "DROP TABLE "+sqlengine.QuoteTable(c, schema, table))
	return err
}

// AddColumn appends one column to an existing table.
func (DDLEditor) AddColumn(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, col ColumnDef) error {
	def, err := columnDefinition(c, col, false)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "ALTER TABLE "+sqlengine.QuoteTable(c, schema, table)+" ADD COLUMN "+def)
	return err
}

// DropColumn removes a column from an existing table.
func (DDLEditor) DropColumn(ctx context.Context, db *sql.DB, c model.Connection, schema, table, column string) error {
	if column == "" {
		return errors.New("column name is required")
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s",
		sqlengine.QuoteTable(c, schema, table), sqlengine.QuoteIdent(c.Type, column)))
	return err
}

// CreateIndex adds a (unique) index on one or more columns.
func (DDLEditor) CreateIndex(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, idx IndexDef) error {
	if idx.Name == "" || len(idx.Columns) == 0 {
		return errors.New("index name and columns are required")
	}
	q := "CREATE "
	if idx.Unique {
		q += "UNIQUE "
	}
	cols := make([]string, len(idx.Columns))
	for i, col := range idx.Columns {
		cols[i] = sqlengine.QuoteIdent(c.Type, col)
	}
	q += "INDEX " + sqlengine.QuoteIdent(c.Type, idx.Name) + " ON " +
		sqlengine.QuoteTable(c, schema, table) + " (" + strings.Join(cols, ", ") + ")"
	_, err := db.ExecContext(ctx, q)
	return err
}

// DropIndex removes an index.
func (DDLEditor) DropIndex(ctx context.Context, db *sql.DB, c model.Connection, schema, table, name string) error {
	if name == "" {
		return errors.New("index name is required")
	}
	q := ""
	switch c.Type {
	case model.TypeMySQL:
		q = fmt.Sprintf("DROP INDEX %s ON %s", sqlengine.QuoteIdent(c.Type, name), sqlengine.QuoteTable(c, schema, table))
	case model.TypePostgres:
		if schema == "" {
			schema = "public"
		}
		q = "DROP INDEX " + sqlengine.QuoteIdent(c.Type, schema) + "." + sqlengine.QuoteIdent(c.Type, name)
	default:
		q = "DROP INDEX " + sqlengine.QuoteIdent(c.Type, name)
	}
	_, err := db.ExecContext(ctx, q)
	return err
}

func columnDefinition(c model.Connection, col ColumnDef, inlinePK bool) (string, error) {
	if col.Name == "" {
		return "", errors.New("column name is required")
	}
	typ := strings.TrimSpace(col.Type)
	if typ == "" {
		typ = "TEXT"
	}
	if !validTypeRe.MatchString(typ) {
		return "", fmt.Errorf("invalid column type: %q", typ)
	}
	def := sqlengine.QuoteIdent(c.Type, col.Name) + " " + typ
	if !col.Nullable && !inlinePK {
		def += " NOT NULL"
	}
	if inlinePK {
		def += " PRIMARY KEY"
	}
	if col.Default != "" {
		def += " DEFAULT " + defaultLiteral(col.Default)
	}
	return def, nil
}

func defaultLiteral(v string) string {
	u := strings.ToUpper(strings.TrimSpace(v))
	if u == "NULL" || u == "CURRENT_TIMESTAMP" || u == "TRUE" || u == "FALSE" || regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`).MatchString(v) {
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}
