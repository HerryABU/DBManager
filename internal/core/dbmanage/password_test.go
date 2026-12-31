// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
)

func TestChangePasswordValidation(t *testing.T) {
	cases := []struct {
		name string
		req  PasswordRequest
	}{
		{"empty password", PasswordRequest{Type: model.TypeMySQL, User: "root"}},
		{"sqlite unsupported", PasswordRequest{Type: model.TypeSQLite, NewPassword: "x"}},
		{"unsupported type", PasswordRequest{Type: "oracle", NewPassword: "x"}},
		{"bad mysql target", PasswordRequest{Type: model.TypeMySQL, User: "root", TargetUser: "bad user", NewPassword: "x"}},
		{"bad pg target", PasswordRequest{Type: model.TypePostgres, User: "postgres", TargetUser: "1bad", NewPassword: "x"}},
		{"mysql missing user", PasswordRequest{Type: model.TypeMySQL, NewPassword: "x"}},
		{"pg missing user", PasswordRequest{Type: model.TypePostgres, NewPassword: "x"}},
	}
	for _, tc := range cases {
		if _, err := ChangePassword(context.Background(), tc.req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", tc.name, err)
		}
	}
}

func TestChangeRedisPassword(t *testing.T) {
	addr := startMockRedis(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	out, err := ChangePassword(context.Background(), PasswordRequest{
		Type: model.TypeRedis, Host: host, Port: port, NewPassword: "new-secret-value",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Type != model.TypeRedis || out.User != "default" || len(out.Statements) != 1 {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if strings.Contains(strings.Join(out.Statements, " "), "new-secret-value") {
		t.Fatalf("statement leaks new password: %v", out.Statements)
	}
}
