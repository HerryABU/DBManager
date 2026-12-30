// SPDX-License-Identifier: AGPL-3.0-or-later

package connections

import (
	"encoding/json"
	"testing"
)

func TestConnectionInputAcceptsPassword(t *testing.T) {
	var in connectionInput
	body := `{"name":"srv","type":"ssh","host":"192.168.1.191","port":22,"user":"admin","password":"1234"}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	c := in.connection()
	if c.Password != "1234" || c.User != "admin" || c.Host != "192.168.1.191" {
		t.Fatalf("unexpected decoded connection: %+v", c)
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) == "" || contains(string(b), "1234") {
		t.Fatalf("response must not expose password: %s", b)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
