// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
	res, err := Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.ScannedAt.IsZero() {
		t.Fatal("missing timestamp")
	}
	t.Logf("software=%d databases=%d warnings=%d", len(res.Software), len(res.Databases), len(res.Warnings))
}
