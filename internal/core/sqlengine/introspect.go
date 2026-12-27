// SPDX-License-Identifier: AGPL-3.0-or-later

package sqlengine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// Schemas lists databases (MySQL/SQLite) or schemas (PostgreSQL).
func Schemas(ctx context.Context, db *sql.DB, c model.Connection) ([]model.SchemaInfo, error) {
	switch c.Type {
	case model.TypeSQLite:
		return []model.SchemaInfo{{Name: "main"}}, nil
	case model.TypeMySQL:
		return queryNames(ctx, db, "SHOW DATABASES")
	case model.TypePostgres:
		return queryNames(ctx, db, "SELECT schema_name FROM information_schema.schemata ORDER BY schema_name")
	default:
		return nil, fmt.Errorf("unsupported SQL type: %s", c.Type)
	}
}

func queryNames(ctx context.Context, db *sql.DB, q string) ([]model.SchemaInfo, error) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SchemaInfo
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, model.SchemaInfo{Name: s})
	}
	return out, rows.Err()
}

// Tables lists tables and views in a schema/database.
func Tables(ctx context.Context, db *sql.DB, c model.Connection, schema string) ([]model.TableInfo, error) {
	if schema == "" {
		schema = defaultSchema(c)
	}
	q := ""
	var args []any
	switch c.Type {
	case model.TypeSQLite:
		q = `SELECT name, upper(type) FROM sqlite_master WHERE type IN ('table','view') ORDER BY name`
	case model.TypeMySQL:
		q = `SELECT table_name, table_type FROM information_schema.tables WHERE table_schema = ? ORDER BY table_name`
		args = []any{schema}
	case model.TypePostgres:
		q = `SELECT table_name, table_type FROM information_schema.tables WHERE table_schema = $1 ORDER BY table_name`
		args = []any{schema}
	default:
		return nil, fmt.Errorf("unsupported SQL type: %s", c.Type)
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.TableInfo
	for rows.Next() {
		var t model.TableInfo
		if err := rows.Scan(&t.Name, &t.Type); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func defaultSchema(c model.Connection) string {
	switch c.Type {
	case model.TypeMySQL:
		return c.Database
	case model.TypePostgres:
		return "public"
	default:
		return "main"
	}
}

// TableSchema returns columns, indexes and foreign keys of a table.
func TableSchema(ctx context.Context, db *sql.DB, c model.Connection, schema, table string) (model.TableSchema, error) {
	if schema == "" {
		schema = defaultSchema(c)
	}
	var out model.TableSchema
	var err error
	switch c.Type {
	case model.TypeSQLite:
		out.Columns, err = sqliteColumns(ctx, db, table)
		if err == nil {
			out.Indexes, err = sqliteIndexes(ctx, db, table)
		}
		if err == nil {
			out.ForeignKeys, err = sqliteForeignKeys(ctx, db, table)
		}
	case model.TypeMySQL:
		out.Columns, err = mysqlColumns(ctx, db, schema, table)
		if err == nil {
			out.Indexes, err = mysqlIndexes(ctx, db, schema, table)
		}
		if err == nil {
			out.ForeignKeys, err = mysqlForeignKeys(ctx, db, schema, table)
		}
	case model.TypePostgres:
		out.Columns, err = pgColumns(ctx, db, schema, table)
		if err == nil {
			out.Indexes, err = pgIndexes(ctx, db, schema, table)
		}
		if err == nil {
			out.ForeignKeys, err = pgForeignKeys(ctx, db, schema, table)
		}
	default:
		return out, fmt.Errorf("unsupported SQL type: %s", c.Type)
	}
	return out, err
}

func sqliteColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+quoteIdent(table, `"`)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ColumnInfo
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, model.ColumnInfo{
			Name: name, Type: typ, Nullable: notNull == 0 && pk == 0, Default: dflt.String, PK: pk > 0,
		})
	}
	return out, rows.Err()
}

func sqliteIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA index_list("+quoteIdent(table, `"`)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.IndexInfo
	for rows.Next() {
		var seq, unique, partial int
		var origin any
		var name string
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return nil, err
		}
		idx := model.IndexInfo{Name: name, Unique: unique == 1}
		crows, err := db.QueryContext(ctx, "PRAGMA index_info("+quoteIdent(name, `"`)+")")
		if err != nil {
			return nil, err
		}
		for crows.Next() {
			var seqno, cid int
			var col sql.NullString
			if err := crows.Scan(&seqno, &cid, &col); err != nil {
				_ = crows.Close()
				return nil, err
			}
			if col.Valid {
				idx.Columns = append(idx.Columns, col.String)
			}
		}
		err = crows.Err()
		_ = crows.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, idx)
	}
	return out, rows.Err()
}

func sqliteForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.ForeignKeyInfo, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_list("+quoteIdent(table, `"`)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int]*model.ForeignKeyInfo{}
	for rows.Next() {
		var id, seq int
		var refTable, from string
		var to sql.NullString
		var onUpdate, onDelete, match string
		if err := rows.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			return nil, err
		}
		fk, ok := byID[id]
		if !ok {
			fk = &model.ForeignKeyInfo{Name: fmt.Sprintf("fk_%s_%d", table, id), RefTable: refTable}
			byID[id] = fk
		}
		fk.Columns = append(fk.Columns, from)
		if to.Valid {
			fk.RefColumns = append(fk.RefColumns, to.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []model.ForeignKeyInfo
	for i := 0; i < len(byID); i++ {
		if fk, ok := byID[i]; ok {
			out = append(out, *fk)
		}
	}
	return out, nil
}

func mysqlColumns(ctx context.Context, db *sql.DB, schema, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT column_name, column_type, is_nullable, column_default, column_key
		FROM information_schema.columns WHERE table_schema=? AND table_name=? ORDER BY ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ColumnInfo
	for rows.Next() {
		var c model.ColumnInfo
		var nullable, key string
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &nullable, &dflt, &key); err != nil {
			return nil, err
		}
		c.Nullable = strings.EqualFold(nullable, "YES")
		c.Default = dflt.String
		c.PK = key == "PRI"
		out = append(out, c)
	}
	return out, rows.Err()
}

func mysqlIndexes(ctx context.Context, db *sql.DB, schema, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT index_name, column_name, non_unique
		FROM information_schema.statistics WHERE table_schema=? AND table_name=? ORDER BY index_name, seq_in_index`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.IndexInfo
	byName := map[string]int{}
	for rows.Next() {
		var name, col string
		var nonUnique int
		if err := rows.Scan(&name, &col, &nonUnique); err != nil {
			return nil, err
		}
		if idx, ok := byName[name]; ok {
			out[idx].Columns = append(out[idx].Columns, col)
			continue
		}
		byName[name] = len(out)
		out = append(out, model.IndexInfo{Name: name, Columns: []string{col}, Unique: nonUnique == 0})
	}
	return out, rows.Err()
}

func mysqlForeignKeys(ctx context.Context, db *sql.DB, schema, table string) ([]model.ForeignKeyInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT constraint_name, column_name, referenced_table_name, referenced_column_name
		FROM information_schema.key_column_usage
		WHERE table_schema=? AND table_name=? AND referenced_table_name IS NOT NULL
		ORDER BY constraint_name, ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ForeignKeyInfo
	byName := map[string]int{}
	for rows.Next() {
		var name, col, refTable, refCol string
		if err := rows.Scan(&name, &col, &refTable, &refCol); err != nil {
			return nil, err
		}
		if idx, ok := byName[name]; ok {
			out[idx].Columns = append(out[idx].Columns, col)
			out[idx].RefColumns = append(out[idx].RefColumns, refCol)
			continue
		}
		byName[name] = len(out)
		out = append(out, model.ForeignKeyInfo{
			Name: name, Columns: []string{col}, RefTable: refTable, RefColumns: []string{refCol},
		})
	}
	return out, rows.Err()
}

func pgColumns(ctx context.Context, db *sql.DB, schema, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.column_name, c.data_type, c.is_nullable, c.column_default,
		EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a
		        ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		        WHERE i.indrelid = format('%I.%I', $1, $2)::regclass
		          AND i.indisprimary AND a.attname = c.column_name)
		FROM information_schema.columns c
		WHERE c.table_schema=$1 AND c.table_name=$2 ORDER BY c.ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ColumnInfo
	for rows.Next() {
		var c model.ColumnInfo
		var nullable string
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &nullable, &dflt, &c.PK); err != nil {
			return nil, err
		}
		c.Nullable = strings.EqualFold(nullable, "YES")
		c.Default = dflt.String
		out = append(out, c)
	}
	return out, rows.Err()
}

func pgIndexes(ctx context.Context, db *sql.DB, schema, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.relname, a.attname, ix.indisunique
		FROM pg_class t
		JOIN pg_index ix ON t.oid = ix.indrelid
		JOIN pg_class i ON i.oid = ix.indexrelid
		JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord) ON true
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		WHERE t.oid = format('%I.%I', $1, $2)::regclass
		ORDER BY i.relname, k.ord`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.IndexInfo
	byName := map[string]int{}
	for rows.Next() {
		var name, col string
		var unique bool
		if err := rows.Scan(&name, &col, &unique); err != nil {
			return nil, err
		}
		if idx, ok := byName[name]; ok {
			out[idx].Columns = append(out[idx].Columns, col)
			continue
		}
		byName[name] = len(out)
		out = append(out, model.IndexInfo{Name: name, Columns: []string{col}, Unique: unique})
	}
	return out, rows.Err()
}

func pgForeignKeys(ctx context.Context, db *sql.DB, schema, table string) ([]model.ForeignKeyInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT kcu.constraint_name, kcu.column_name, ccu.table_name, ccu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema AND tc.table_name=kcu.table_name
		JOIN information_schema.referential_constraints rc
		  ON rc.constraint_name=tc.constraint_name AND rc.constraint_schema=tc.table_schema
		JOIN information_schema.key_column_usage ccu
		  ON ccu.constraint_name=rc.unique_constraint_name
		 AND ccu.constraint_schema=rc.unique_constraint_schema
		 AND ccu.ordinal_position=kcu.ordinal_position
		WHERE tc.constraint_type='FOREIGN KEY' AND tc.table_schema=$1 AND tc.table_name=$2
		ORDER BY kcu.constraint_name, kcu.ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ForeignKeyInfo
	byName := map[string]int{}
	for rows.Next() {
		var name, col, refTable, refCol string
		if err := rows.Scan(&name, &col, &refTable, &refCol); err != nil {
			return nil, err
		}
		if idx, ok := byName[name]; ok {
			out[idx].Columns = append(out[idx].Columns, col)
			out[idx].RefColumns = append(out[idx].RefColumns, refCol)
			continue
		}
		byName[name] = len(out)
		out = append(out, model.ForeignKeyInfo{
			Name: name, Columns: []string{col}, RefTable: refTable, RefColumns: []string{refCol},
		})
	}
	return out, rows.Err()
}

// Rows reads a page of rows from a table, ordered by primary key when available.
func Rows(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, limit, offset int) (model.QueryResult, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	q := quoteTable(c, schema, table) + " "
	var args []any
	if c.Type == model.TypeMySQL {
		q += "LIMIT ?, ?"
		args = []any{offset, limit}
	} else {
		q += fmt.Sprintf("LIMIT %d OFFSET %d", limit, offset)
	}
	return execOne(ctx, db, "SELECT * FROM "+q, args...)
}

// QuoteTable returns a dialect-safe schema-qualified table reference.
func QuoteTable(c model.Connection, schema, table string) string {
	q := identQuoter(c.Type)
	if c.Type == model.TypeSQLite {
		return quoteIdent(table, q)
	}
	if schema == "" {
		schema = defaultSchema(c)
	}
	return quoteIdent(schema, q) + "." + quoteIdent(table, q)
}

func quoteTable(c model.Connection, schema, table string) string {
	return QuoteTable(c, schema, table)
}
