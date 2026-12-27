// SPDX-License-Identifier: AGPL-3.0-or-later

package redissrv

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// startMockRedis records RESP commands sent by go-redis without requiring a Redis server.
func startMockRedis(t *testing.T) (string, chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cmds := make(chan string, 64)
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
						if _, err := readFull(r, buf); err != nil {
							return
						}
						parts[i] = string(buf[:sz])
					}
					cmd := strings.ToUpper(parts[0])
					select {
					case cmds <- cmd:
					default:
					}
					switch cmd {
					case "HELLO":
						fmt.Fprint(c, "-ERR unknown command 'HELLO'\r\n")
					case "PING":
						fmt.Fprint(c, "+PONG\r\n")
					case "HSET", "HDEL", "SADD", "SREM", "ZADD", "ZREM", "LREM", "RPUSH", "LPUSH", "DEL":
						fmt.Fprint(c, ":1\r\n")
					default:
						fmt.Fprint(c, "+OK\r\n")
					}
				}
			}(conn)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String(), cmds
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func drain(cmds chan string) {
	for {
		select {
		case <-cmds:
		default:
			return
		}
	}
}

func expectCmd(t *testing.T, cmds chan string, want string) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case got := <-cmds:
			if got == want {
				return
			}
		case <-timeout:
			t.Fatalf("expected command %s", want)
		}
	}
}

func TestApplyValueEdit(t *testing.T) {
	addr, cmds := startMockRedis(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	c := model.Connection{Type: model.TypeRedis, Host: host, Port: port}
	svc := New(false)
	ctx := context.Background()

	cases := []struct {
		in   ValueEdit
		want string
	}{
		{ValueEdit{Type: "string", Key: "k", Value: "v", TTL: 60}, "SET"},
		{ValueEdit{Type: "hash", Key: "h", Field: "f", Value: "v"}, "HSET"},
		{ValueEdit{Type: "list", Key: "l", Action: "push", Value: "v"}, "RPUSH"},
		{ValueEdit{Type: "list", Key: "l", Action: "set", Index: 0, Value: "v"}, "LSET"},
		{ValueEdit{Type: "set", Key: "s", Member: "m"}, "SADD"},
		{ValueEdit{Type: "zset", Key: "z", Member: "m", Score: 2.5}, "ZADD"},
		{ValueEdit{Type: "hash", Key: "h", Field: "f", Delete: true}, "HDEL"},
	}
	for _, tc := range cases {
		drain(cmds)
		if err := svc.ApplyValueEdit(ctx, c, tc.in); err != nil {
			t.Fatalf("%+v: %v", tc.in, err)
		}
		expectCmd(t, cmds, tc.want)
	}
	if err := svc.ApplyValueEdit(ctx, c, ValueEdit{Type: "string", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	svc.DisableDangerous = true
	if err := svc.ApplyValueEdit(ctx, c, ValueEdit{Type: "string", Key: "k", Delete: true}); err == nil {
		t.Fatal("expected dangerous operation rejection")
	}
}
