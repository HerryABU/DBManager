// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"strings"
	"testing"
)

func TestValidateDBName(t *testing.T) {
	good := []string{"app", "my_db", "测试库", "db-2026", "a b"}
	for _, name := range good {
		if err := validateDBName(name, 64); err != nil {
			t.Errorf("validateDBName(%q) = %v, want nil", name, err)
		}
	}
	bad := []string{"", " lead", "trail ", "a/b", "a\\b", "a`b", `a"b`, "a'b", "a\x00b", "a\nb", strings.Repeat("x", 65)}
	for _, name := range bad {
		if err := validateDBName(name, 64); err == nil {
			t.Errorf("validateDBName(%q) = nil, want error", name)
		}
	}
}

func TestQuoting(t *testing.T) {
	if got := quoteMySQLIdent("a`b"); got != "`a``b`" {
		t.Fatalf("quoteMySQLIdent = %q", got)
	}
	if got := quoteIdent(`a"b`); got != `"a""b"` {
		t.Fatalf("quoteIdent = %q", got)
	}
	if got := quoteLiteral("it's"); got != "'it''s'" {
		t.Fatalf("quoteLiteral = %q", got)
	}
	if got := quoteMySQLLiteral(`p'a\ss`); got != `'p''a\\ss'` {
		t.Fatalf("quoteMySQLLiteral = %q", got)
	}
}

func TestValidateUsers(t *testing.T) {
	if err := validateMySQLUser("app_user-1.x"); err != nil {
		t.Fatalf("valid mysql user rejected: %v", err)
	}
	if err := validateMySQLUser("bad user"); err == nil {
		t.Fatal("expected mysql user error")
	}
	if err := validatePGUser("app_user"); err != nil {
		t.Fatalf("valid pg user rejected: %v", err)
	}
	if err := validatePGUser("1bad"); err == nil {
		t.Fatal("expected pg user error")
	}
}
