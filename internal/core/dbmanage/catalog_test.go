// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"testing"

	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/core/model"
)

func TestBuildCatalogMergesSavedAndDiscovered(t *testing.T) {
	conns := []model.Connection{
		{ID: "c1", Name: "prod", Type: model.TypeMySQL, Host: "127.0.0.1", Port: 3306, User: "root", Database: "nvs_mysql_test"},
		{ID: "c3", Name: "mysql-server", Type: model.TypeMySQL, Host: "127.0.0.1", Port: 3306, User: "root"},
		{ID: "c2", Name: "local", Type: model.TypeSQLite, FilePath: "/data/app.db"},
	}
	discovered := []discover.Database{
		{Name: "nvs_mysql_test", Type: "mariadb", Host: "127.0.0.1", Port: 3306, Source: "datadir"},
		{Name: "stress_mysql", Type: "mariadb", Host: "127.0.0.1", Port: 3306, Source: "datadir"},
		{Name: "app.db", Type: "sqlite", Path: "/data/app.db", Source: "scan"},
		{Name: "extra.db", Type: "sqlite", Path: "/data/extra.db", Source: "scan"},
		{Name: "oid:16384", Type: "postgres", Path: "/var/lib/postgresql/16/main/base/16384", Source: "datadir"},
	}
	cat := BuildCatalog(conns, discovered)
	if len(cat.Kinds) != 4 {
		t.Fatalf("kinds = %d", len(cat.Kinds))
	}
	byType := map[string]Kind{}
	for _, k := range cat.Kinds {
		byType[k.Type] = k
	}
	mysql := byType[model.TypeMySQL]
	if len(mysql.Databases) != 2 {
		t.Fatalf("mysql databases = %+v", mysql.Databases)
	}
	if !mysql.Databases[0].Saved || mysql.Databases[0].Name != "nvs_mysql_test" || mysql.Databases[1].Name != "stress_mysql" {
		t.Fatalf("mysql databases order/dedup wrong: %+v", mysql.Databases)
	}
	if len(mysql.Servers) != 1 || mysql.Servers[0].ConnectionID != "c1" {
		t.Fatalf("mysql servers = %+v", mysql.Servers)
	}
	sqlite := byType[model.TypeSQLite]
	if len(sqlite.Databases) != 2 {
		t.Fatalf("sqlite databases = %+v", sqlite.Databases)
	}
	if !sqlite.Databases[0].Saved || sqlite.Databases[0].ConnectionID != "c2" {
		t.Fatalf("saved sqlite should come first: %+v", sqlite.Databases)
	}
	if pg := byType[model.TypePostgres]; len(pg.Databases) != 0 {
		t.Fatalf("postgres oid dirs should be skipped: %+v", pg.Databases)
	}
}
