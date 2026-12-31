// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	mysqlUserRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,31}$`)
	pgUserRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func existsf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrExists, fmt.Sprintf(format, args...))
}

// validateDBName rejects empty, control, path separator and quote characters.
func validateDBName(name string, maxRunes int) error {
	if name == "" {
		return invalidf("database name is required")
	}
	if strings.TrimSpace(name) != name {
		return invalidf("database name must not start or end with spaces")
	}
	if utf8.RuneCountInString(name) > maxRunes {
		return invalidf("database name is too long (max %d characters)", maxRunes)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return invalidf("database name contains control characters")
		}
		switch r {
		case '/', '\\', '"', '`', '\'':
			return invalidf("database name contains unsupported character %q", r)
		}
	}
	return nil
}

func validateMySQLUser(user string) error {
	if !mysqlUserRe.MatchString(user) {
		return invalidf("invalid MySQL user name (letters, digits, _ . -; max 32)")
	}
	return nil
}

func validatePGUser(user string) error {
	if !pgUserRe.MatchString(user) {
		return invalidf("invalid PostgreSQL role name (letters, digits, _; must start with letter or _; max 63)")
	}
	return nil
}

func validatePassword(pw string) error {
	if pw == "" {
		return invalidf("password is required when creating a user")
	}
	if len(pw) > 512 {
		return invalidf("password is too long")
	}
	return nil
}

// quoteMySQLIdent backtick-quotes a MySQL identifier.
func quoteMySQLIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// quoteIdent double-quotes a standard SQL identifier (PostgreSQL/SQLite).
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// quoteLiteral produces a standard SQL string literal.
func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// quoteMySQLLiteral escapes backslashes and single quotes for MySQL string literals.
func quoteMySQLLiteral(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "'", "''")
	s = strings.ReplaceAll(s, "\x00", `\0`)
	return "'" + s + "'"
}

func hostOr(host, fallback string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return fallback
	}
	return host
}

func portOr(port, fallback int) int {
	if port <= 0 {
		return fallback
	}
	return port
}

func isAlreadyExistsErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already exists") || strings.Contains(msg, "exists")
}
