// SPDX-License-Identifier: AGPL-3.0-or-later

package edit

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

func TestDDLEditor(t *testing.T) {
	ctx := context.Background()
	c := model.Connection{Type: model.TypeSQLite, FilePath: filepath.Join(t.TempDir(), "ddl.db")}
	db, err := sqlengine.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	e := DDLEditor{}
	if err := e.CreateTable(ctx, db, c, "main", "items", []ColumnDef{
		{Name: "id", Type: "INTEGER", PK: true},
		{Name: "title", Type: "TEXT", Nullable: false, Default: "untitled"},
	}); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := e.AddColumn(ctx, db, c, "main", "items", ColumnDef{Name: "price", Type: "REAL", Nullable: true}); err != nil {
		t.Fatalf("add column: %v", err)
	}
	if err := e.CreateIndex(ctx, db, c, "main", "items", IndexDef{Name: "idx_title", Columns: []string{"title"}, Unique: true}); err != nil {
		t.Fatalf("create index: %v", err)
	}
	ts, err := sqlengine.TableSchema(ctx, db, c, "main", "items")
	if err != nil || len(ts.Columns) != 3 || !ts.Columns[0].PK || len(ts.Indexes) != 1 {
		t.Fatalf("inspect: %v %+v", err, ts)
	}
	if err := e.DropIndex(ctx, db, c, "main", "items", "idx_title"); err != nil {
		t.Fatalf("drop index: %v", err)
	}
	if err := e.DropColumn(ctx, db, c, "main", "items", "price"); err != nil {
		t.Fatalf("drop column: %v", err)
	}
	if err := e.DropTable(ctx, db, c, "main", "items"); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	tables, err := sqlengine.Tables(ctx, db, c, "main")
	if err != nil || len(tables) != 0 {
		t.Fatalf("after drop: %v %+v", err, tables)
	}
	if err := e.CreateTable(ctx, db, c, "main", "bad", []ColumnDef{{Name: "x", Type: "TEXT; DROP TABLE users"}}); err == nil {
		t.Fatal("expected invalid type rejection")
	}
}
