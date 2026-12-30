// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"golang.org/x/crypto/ssh"
)

const maxOutput = 512 * 1024

// Dial opens an SSH client for a remote host connection.
func Dial(ctx context.Context, c model.Connection) (*ssh.Client, error) {
	port := c.Port
	if port == 0 {
		port = 22
	}
	cfg := &ssh.ClientConfig{
		User:            c.User,
		Auth:            []ssh.AuthMethod{ssh.Password(c.Password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         8 * time.Second,
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(port))
	type dialResult struct {
		client *ssh.Client
		err    error
	}
	ch := make(chan dialResult, 1)
	go func() {
		cl, err := ssh.Dial("tcp", addr, cfg)
		ch <- dialResult{cl, err}
	}()
	select {
	case res := <-ch:
		if res.err != nil {
			return nil, fmt.Errorf("ssh dial %s: %w", addr, res.err)
		}
		return res.client, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Ping verifies SSH connectivity and returns the remote username.
func Ping(ctx context.Context, c model.Connection) (string, error) {
	cl, err := Dial(ctx, c)
	if err != nil {
		return "", err
	}
	defer cl.Close()
	out, err := Run(ctx, cl, "whoami", 5*time.Second)
	if err != nil {
		return "", err
	}
	return trimOutput(out), nil
}

// Run executes a read-only command on a remote host with a bounded timeout.
func Run(ctx context.Context, cl *ssh.Client, command string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	sess, err := cl.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	type runResult struct {
		out []byte
		err error
	}
	ch := make(chan runResult, 1)
	go func() {
		b, err := sess.CombinedOutput(command)
		ch <- runResult{b, err}
	}()
	select {
	case res := <-ch:
		out := res.out
		if len(out) > maxOutput {
			out = out[:maxOutput]
		}
		return string(out), res.err
	case <-ctx.Done():
		_ = sess.Close()
		return "", ctx.Err()
	case <-time.After(timeout):
		_ = sess.Close()
		return "", fmt.Errorf("remote command timed out after %s", timeout)
	}
}

func trimOutput(s string) string {
	out := make([]byte, 0, len(s))
	for _, ch := range s {
		if ch == '\n' || ch == '\r' {
			break
		}
		out = append(out, byte(ch))
	}
	return string(out)
}
