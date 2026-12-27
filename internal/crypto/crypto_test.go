// SPDX-License-Identifier: AGPL-3.0-or-later

package crypto

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProtectorRoundTrip(t *testing.T) {
	dir := t.TempDir()
	kp := filepath.Join(dir, "master.key")
	p, err := Init("", kp)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Generated() {
		t.Fatal("expected key generation on first run")
	}
	token, err := p.Encrypt("s3cr3t")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(token, "s3cr3t") || !strings.HasPrefix(token, "v1:") {
		t.Fatalf("unexpected token format: %q", token)
	}
	plain, err := p.Decrypt(token)
	if err != nil || plain != "s3cr3t" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}
	p2, err := Init("", kp)
	if err != nil || p2.Generated() {
		t.Fatalf("reload failed: %v", err)
	}
	if plain, err = p2.Decrypt(token); err != nil || plain != "s3cr3t" {
		t.Fatalf("reload decrypt failed: %q %v", plain, err)
	}
	p3, err := Init("another-master-key", kp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p3.Decrypt(token); err == nil {
		t.Fatal("expected failure with different master key")
	}
	info, err := os.Stat(kp)
	if err != nil {
		t.Fatalf("stat key file: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("key file permissions: %v", info.Mode().Perm())
	}
}
