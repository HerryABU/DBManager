// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
)

func TestCreateSQLiteDefaultPath(t *testing.T) {
	dir := t.TempDir()
	out, err := Create(context.Background(), dir, CreateRequest{Type: model.TypeSQLite, Name: "notes"})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "databases", "notes.db")
	if out.Connection.FilePath != want || out.Connection.Type != model.TypeSQLite || out.Connection.Name != "notes" {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("sqlite file not created: %v", err)
	}
	if len(out.Statements) != 1 {
		t.Fatalf("statements: %v", out.Statements)
	}
	_, err = Create(context.Background(), dir, CreateRequest{Type: model.TypeSQLite, Name: "notes"})
	if !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate create error = %v, want ErrExists", err)
	}
}

func TestCreateSQLiteCustomPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "custom.sqlite")
	out, err := Create(context.Background(), dir, CreateRequest{Type: model.TypeSQLite, FilePath: path})
	if err != nil {
		t.Fatal(err)
	}
	if out.Connection.FilePath != path || out.Connection.Name != "custom" {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("custom sqlite file missing: %v", err)
	}
	if _, err := Create(context.Background(), dir, CreateRequest{Type: model.TypeSQLite, Name: "x", FilePath: path}); !errors.Is(err, ErrExists) {
		t.Fatalf("existing file error = %v, want ErrExists", err)
	}
}

func TestCreateInvalid(t *testing.T) {
	if _, err := Create(context.Background(), t.TempDir(), CreateRequest{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty type error = %v", err)
	}
	if _, err := Create(context.Background(), t.TempDir(), CreateRequest{Type: "oracle", Name: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unsupported type error = %v", err)
	}
	if _, err := Create(context.Background(), t.TempDir(), CreateRequest{Type: model.TypeMySQL, Name: "a/b", User: "root"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid mysql name error = %v", err)
	}
}
