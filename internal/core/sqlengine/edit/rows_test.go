// SPDX-License-Identifier: AGPL-3.0-or-later

package edit

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

func TestRowEditor(t *testing.T) {
	ctx := context.Background()
	c := model.Connection{Type: model.TypeSQLite, FilePath: filepath.Join(t.TempDir(), "rows.db")}
	db, err := sqlengine.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, age INTEGER)"); err != nil {
		t.Fatal(err)
	}

	e := RowEditor{}
	n, err := e.Insert(ctx, db, c, "main", "users", ColumnValues{"name": "alice", "age": 30})
	if err != nil || n != 1 {
		t.Fatalf("insert: %d %v", n, err)
	}
	n, err = e.Update(ctx, db, c, "main", "users", ColumnValues{"id": 1}, ColumnValues{"name": "bob", "age": nil})
	if err != nil || n != 1 {
		t.Fatalf("update: %d %v", n, err)
	}
	res, err := sqlengine.Rows(ctx, db, c, "main", "users", 10, 0)
	if err != nil || len(res.Rows) != 1 || res.Rows[0][1] != "bob" || res.Rows[0][2] != nil {
		t.Fatalf("verify update: %v %+v", err, res.Rows)
	}
	n, err = e.Delete(ctx, db, c, "main", "users", ColumnValues{"id": 1})
	if err != nil || n != 1 {
		t.Fatalf("delete: %d %v", n, err)
	}
	res, err = sqlengine.Rows(ctx, db, c, "main", "users", 10, 0)
	if err != nil || len(res.Rows) != 0 {
		t.Fatalf("verify delete: %v %+v", err, res.Rows)
	}

	if _, err := db.ExecContext(ctx, "CREATE TABLE nopk (name TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Delete(ctx, db, c, "main", "nopk", ColumnValues{"name": "x"}); err == nil {
		t.Fatal("expected error for table without primary key")
	}
}
