// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/crypto"
)

func TestScanViewFlow(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{DataDir: t.TempDir(), LogLevel: "error"}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	protector, err := crypto.Init("tui-test-key", cfg.KeyPath())
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := connmgr.New(cfg, protector)
	if err != nil {
		t.Fatal(err)
	}
	dbFile := filepath.Join(dir, "sample.db")
	if err := os.WriteFile(dbFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	m := newModel(cfg, mgr)
	m.startScan()
	if !m.scanning {
		t.Fatal("expected scanning mode")
	}
	m.scanDir.SetValue(dir)
	m.runScan()
	if len(m.scanFiles) != 1 || m.scanFiles[0].Name != "sample.db" {
		t.Fatalf("unexpected scan files: %+v", m.scanFiles)
	}
	m.importSelectedScan()
	if m.scanning {
		t.Fatal("expected scanning mode to close after import")
	}
	conns, err := mgr.List()
	if err != nil || len(conns) != 1 || conns[0].FilePath != dbFile {
		t.Fatalf("import failed: %v %+v", err, conns)
	}
}
