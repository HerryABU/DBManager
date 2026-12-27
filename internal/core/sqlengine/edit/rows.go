// SPDX-License-Identifier: AGPL-3.0-or-later

package edit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// RowEditor performs parameterized row-level INSERT/UPDATE/DELETE across SQL dialects.
type RowEditor struct{}

// ColumnValues maps column names to values (nil means SQL NULL).
type ColumnValues map[string]any

// Insert adds one row and returns the number of affected rows.
func (RowEditor) Insert(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, values ColumnValues) (int64, error) {
	if len(values) == 0 {
		return 0, errors.New("no values supplied")
	}
	cols := sortedKeys(values)
	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		sqlengine.QuoteTable(c, schema, table),
		quotedColumns(c, cols),
		placeholders(c, 1, len(cols)),
	)
	args := make([]any, len(cols))
	for i, k := range cols {
		args[i] = NormalizeJSONValue(values[k])
	}
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Update modifies one row identified by its primary key.
func (RowEditor) Update(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, pk, values ColumnValues) (int64, error) {
	if len(values) == 0 {
		return 0, errors.New("no values supplied")
	}
	pkCols, err := primaryKeyColumns(ctx, db, c, schema, table)
	if err != nil {
		return 0, err
	}
	cols := sortedKeys(values)
	args := make([]any, 0, len(cols)+len(pkCols))
	sets := make([]string, len(cols))
	for i, k := range cols {
		sets[i] = fmt.Sprintf("%s = %s", sqlengine.QuoteIdent(c.Type, k), placeholder(c, i+1))
		args = append(args, NormalizeJSONValue(values[k]))
	}
	where, whereArgs, err := buildWhere(c, pkCols, pk, len(cols)+1)
	if err != nil {
		return 0, err
	}
	args = append(args, whereArgs...)
	q := fmt.Sprintf("UPDATE %s SET %s WHERE %s", sqlengine.QuoteTable(c, schema, table), strings.Join(sets, ", "), where)
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Delete removes one row identified by its primary key.
func (RowEditor) Delete(ctx context.Context, db *sql.DB, c model.Connection, schema, table string, pk ColumnValues) (int64, error) {
	pkCols, err := primaryKeyColumns(ctx, db, c, schema, table)
	if err != nil {
		return 0, err
	}
	where, args, err := buildWhere(c, pkCols, pk, 1)
	if err != nil {
		return 0, err
	}
	q := fmt.Sprintf("DELETE FROM %s WHERE %s", sqlengine.QuoteTable(c, schema, table), where)
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func primaryKeyColumns(ctx context.Context, db *sql.DB, c model.Connection, schema, table string) ([]string, error) {
	ts, err := sqlengine.TableSchema(ctx, db, c, schema, table)
	if err != nil {
		return nil, err
	}
	var cols []string
	for _, col := range ts.Columns {
		if col.PK {
			cols = append(cols, col.Name)
		}
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("table %s has no primary key; use SQL workspace instead", table)
	}
	return cols, nil
}

func buildWhere(c model.Connection, pkCols []string, pk ColumnValues, startPos int) (string, []any, error) {
	if len(pk) == 0 {
		return "", nil, errors.New("primary key values are required")
	}
	parts := make([]string, 0, len(pkCols))
	args := make([]any, 0, len(pkCols))
	for i, col := range pkCols {
		v, ok := lookupPK(pk, col)
		if !ok {
			return "", nil, fmt.Errorf("missing primary key column: %s", col)
		}
		parts = append(parts, fmt.Sprintf("%s = %s", sqlengine.QuoteIdent(c.Type, col), placeholder(c, startPos+i)))
		args = append(args, NormalizeJSONValue(v))
	}
	return strings.Join(parts, " AND "), args, nil
}

func lookupPK(pk ColumnValues, col string) (any, bool) {
	for k, v := range pk {
		if strings.EqualFold(k, col) {
			return v, true
		}
	}
	return nil, false
}

func sortedKeys(m ColumnValues) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func quotedColumns(c model.Connection, cols []string) string {
	q := make([]string, len(cols))
	for i, col := range cols {
		q[i] = sqlengine.QuoteIdent(c.Type, col)
	}
	return strings.Join(q, ", ")
}

func placeholder(c model.Connection, pos int) string {
	if c.Type == model.TypePostgres {
		return fmt.Sprintf("$%d", pos)
	}
	return "?"
}

func placeholders(c model.Connection, start, count int) string {
	parts := make([]string, count)
	for i := 0; i < count; i++ {
		parts[i] = placeholder(c, start+i)
	}
	return strings.Join(parts, ", ")
}

// NormalizeJSONValue converts decoded JSON scalars into driver-friendly values.
func NormalizeJSONValue(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && x >= math.MinInt64 && x <= math.MaxInt64 {
			return int64(x)
		}
	case map[string]any, []any:
		if b, err := json.Marshal(x); err == nil {
			return string(b)
		}
	}
	return v
}
