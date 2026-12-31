// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"path/filepath"
	"testing"
)

// TestDefaultHonorsDataDirWithoutHome ensures the server can start under
// service managers (systemd, Windows service) that do not define HOME.
func TestDefaultHonorsDataDirWithoutHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DBM_DATA_DIR", dir)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", "")
	t.Setenv("LOCALAPPDATA", "")

	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default with DBM_DATA_DIR and no HOME: %v", err)
	}
	if cfg.DataDir != dir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, dir)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load with DBM_DATA_DIR and no HOME: %v", err)
	}
	if loaded.DataDir != filepath.Clean(dir) {
		t.Fatalf("loaded DataDir = %q, want %q", loaded.DataDir, filepath.Clean(dir))
	}
	if loaded.ConfigFile != filepath.Join(dir, "config.json") {
		t.Fatalf("ConfigFile = %q", loaded.ConfigFile)
	}
	if err := loaded.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
}
