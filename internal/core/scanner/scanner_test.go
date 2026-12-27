// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanDepthAndExclusions(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"root.db", "ignore.txt",
		filepath.Join("sub", "app.sqlite"),
		filepath.Join("sub", "deep", "nested.db3"),
		filepath.Join(".git", "hidden.db"),
	}
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	res, err := Scan(context.Background(), Options{Root: root, MaxDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Name != "root.db" {
		t.Fatalf("depth 1: %+v", res.Files)
	}

	res, err = Scan(context.Background(), Options{Root: root, MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 {
		t.Fatalf("depth 2: expected 2 db files, got %d: %+v", len(res.Files), res.Files)
	}
	for _, f := range res.Files {
		if f.Name == "hidden.db" {
			t.Fatal("excluded directory was scanned")
		}
	}

	res, err = Scan(context.Background(), Options{Root: root, MaxDepth: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("depth 5: expected 3 db files, got %d: %+v", len(res.Files), res.Files)
	}
}

func TestScanRootsBoundary(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(context.Background(), Options{Root: other, AllowedRoots: []string{root}}); err == nil {
		t.Fatal("expected out-of-roots error")
	}
}
