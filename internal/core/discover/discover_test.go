// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

func TestParseConfigAndHelpers(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "my.cnf")
	if err := os.WriteFile(cfg, []byte("[mysqld]\n# comment\ndatadir = /var/lib/mysql-custom\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := parseConfigValue(cfg, "datadir"); got != "/var/lib/mysql-custom" {
		t.Fatalf("datadir: %q", got)
	}
	if !isNumeric("16384") || isNumeric("base") || isNumeric("") {
		t.Fatal("isNumeric failed")
	}
}

func TestDiscoverLocal(t *testing.T) {
	res, err := Discover(context.Background(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.ScannedAt.IsZero() {
		t.Fatal("missing timestamp")
	}
	t.Logf("software=%d databases=%d warnings=%d", len(res.Software), len(res.Databases), len(res.Warnings))
}

func TestInspectSQLiteContent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sample.db")
	conn, err := sqlengine.Open(context.Background(), model.Connection{Type: model.TypeSQLite, FilePath: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec("CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT); INSERT INTO items (name) VALUES ('alpha'), ('beta');")
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	items := []Database{{Name: "sample.db", Type: "sqlite", Path: dbPath}}
	contents := Inspect(context.Background(), items, InspectOptions{})
	if len(contents) != 1 || len(contents[0].Tables) != 1 {
		t.Fatalf("unexpected inspection: %+v", contents)
	}
	tbl := contents[0].Tables[0]
	if tbl.Name != "items" || len(tbl.Rows) != 2 || tbl.Rows[0][1] != "alpha" {
		t.Fatalf("unexpected table preview: %+v", tbl)
	}
}
