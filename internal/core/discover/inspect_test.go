// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"fmt"
	"testing"
)

func TestInterleaveDatabasesCoversEveryInstance(t *testing.T) {
	dbs := []Database{}
	for i := 0; i < 20; i++ {
		dbs = append(dbs, Database{Name: fmt.Sprintf("maria_%d", i), Type: "mariadb", Host: "127.0.0.1", Port: 3306})
	}
	for i := 0; i < 4; i++ {
		dbs = append(dbs, Database{Name: fmt.Sprintf("mysql8_%d", i), Type: "mysql", Host: "127.0.0.1", Port: 3307})
	}
	dbs = append(dbs, Database{Name: "pg_main", Type: "postgres", Port: 5432})

	got := interleaveDatabases(dbs, 16)
	if len(got) != 16 {
		t.Fatalf("len = %d, want 16", len(got))
	}
	seen := map[string]bool{}
	for _, d := range got {
		seen[d.Name] = true
	}
	if !seen["mysql8_0"] || !seen["pg_main"] || !seen["maria_0"] {
		t.Fatalf("not all instances covered: %v", seen)
	}
}
