// SPDX-License-Identifier: AGPL-3.0-or-later

package sqlengine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
)

func TestSQLiteEngine(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	c := model.Connection{Name: "local", Type: model.TypeSQLite, FilePath: path}
	db, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	e := &Engine{AllowMultiStatement: true}
	res, err := e.Query(ctx, db, `CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL); INSERT INTO items (name) VALUES ('a'), ('b'), ('c');`, true)
	if err != nil || len(res) != 2 {
		t.Fatalf("create/insert failed: %v %+v", err, res)
	}
	if res[1].Affected != 3 {
		t.Fatalf("expected 3 affected, got %d", res[1].Affected)
	}
	schemas, err := Schemas(ctx, db, c)
	if err != nil || len(schemas) != 1 || schemas[0].Name != "main" {
		t.Fatalf("schemas: %v %+v", err, schemas)
	}
	tables, err := Tables(ctx, db, c, "main")
	if err != nil || len(tables) != 1 || tables[0].Name != "items" {
		t.Fatalf("tables: %v %+v", err, tables)
	}
	ts, err := TableSchema(ctx, db, c, "main", "items")
	if err != nil || len(ts.Columns) != 2 || !ts.Columns[0].PK || ts.Columns[1].Nullable {
		t.Fatalf("columns: %v %+v", err, ts.Columns)
	}
	page, err := Rows(ctx, db, c, "main", "items", 2, 1)
	if err != nil || len(page.Rows) != 2 || page.Rows[0][1] != "b" {
		t.Fatalf("rows: %v %+v", err, page)
	}
}

func TestDangerousSQLAndSplit(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"DROP TABLE users", true},
		{"-- note\nTRUNCATE TABLE users", true},
		{"DELETE FROM users", true},
		{"DELETE FROM users WHERE id = 1", false},
		{"UPDATE users SET a = 1", true},
		{"UPDATE users SET a = 1 WHERE id = 1", false},
		{"SELECT * FROM users", false},
	}
	for _, tc := range cases {
		if got := IsDangerous(tc.sql); got != tc.want {
			t.Errorf("IsDangerous(%q) = %v, want %v", tc.sql, got, tc.want)
		}
	}
	stmts := SplitStatements("SELECT ';'; SELECT \"a;b\"; -- ;\nSELECT 1")
	if len(stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d: %q", len(stmts), stmts)
	}
}
