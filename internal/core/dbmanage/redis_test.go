// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// startMockRedis answers PING/SET so Redis creation can be tested without a server.
func startMockRedis(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					if !strings.HasPrefix(line, "*") {
						return
					}
					n, err := strconv.Atoi(line[1:])
					if err != nil || n <= 0 || n > 64 {
						return
					}
					parts := make([]string, n)
					for i := 0; i < n; i++ {
						hdr, err := r.ReadString('\n')
						if err != nil {
							return
						}
						sz, err := strconv.Atoi(strings.TrimRight(strings.TrimPrefix(hdr, "$"), "\r\n"))
						if err != nil || sz < 0 || sz > 1<<20 {
							return
						}
						buf := make([]byte, sz+2)
						total := 0
						for total < len(buf) {
							m, err := r.Read(buf[total:])
							total += m
							if err != nil {
								return
							}
						}
						parts[i] = string(buf[:sz])
					}
					switch strings.ToUpper(parts[0]) {
					case "HELLO":
						fmt.Fprint(c, "-ERR unknown command 'HELLO'\r\n")
					case "PING":
						fmt.Fprint(c, "+PONG\r\n")
					case "SET":
						fmt.Fprint(c, "+OK\r\n")
					default:
						fmt.Fprint(c, "+OK\r\n")
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func TestCreateRedis(t *testing.T) {
	addr := startMockRedis(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	out, err := Create(context.Background(), t.TempDir(), CreateRequest{
		Type: model.TypeRedis, Name: "cache", Host: host, Port: port,
		RedisDB: 2, Key: "init:key", Value: "hello", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := out.Connection
	if c.Type != model.TypeRedis || c.Name != "cache" || c.RedisDB != 2 || c.Host != host || c.Port != port {
		t.Fatalf("unexpected redis connection: %+v", c)
	}
	if len(out.Statements) != 1 || !strings.Contains(out.Statements[0], "SET init:key hello EX 60") {
		t.Fatalf("statements = %v", out.Statements)
	}
	if _, err := Create(context.Background(), t.TempDir(), CreateRequest{Type: model.TypeRedis}); err == nil {
		t.Fatal("expected error for missing name")
	}
}
