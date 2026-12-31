// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/daemon"
)

type daemonState struct {
	Addr     string `json:"addr"`
	BasePath string `json:"base_path"`
	PID      int    `json:"pid,omitempty"`
}

func statePath(pidFile string) string {
	return strings.TrimSuffix(pidFile, ".pid") + ".state"
}

func writeState(pidFile string, st daemonState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(pidFile), b, 0o600)
}

func readState(pidFile string) (daemonState, bool) {
	b, err := os.ReadFile(statePath(pidFile))
	if err != nil {
		return daemonState{}, false
	}
	var st daemonState
	if err := json.Unmarshal(b, &st); err != nil {
		return daemonState{}, false
	}
	return st, true
}

func healthURL(addr, basePath string) string {
	host := addr
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	host = strings.Replace(host, "0.0.0.0:", "127.0.0.1:", 1)
	host = strings.Replace(host, "[::]:", "127.0.0.1:", 1)
	bp := strings.TrimRight(basePath, "/")
	return "http://" + host + bp + "/api/health"
}

func waitHealthy(addr, basePath string, timeout time.Duration, pidFile string) (bool, string) {
	url := healthURL(addr, basePath)
	client := &http.Client{Timeout: 800 * time.Millisecond}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if st, _ := daemon.StatusOf(pidFile); !st.Running {
			return false, "process exited during startup"
		}
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true, ""
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false, "health check timed out: " + url
}

func logTail(path string, max int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(b) > max {
		b = b[len(b)-max:]
	}
	return strings.TrimSpace(string(b))
}

func displayURL(addr, basePath string) string {
	url := strings.TrimSuffix(healthURL(addr, basePath), "/api/health")
	if !strings.HasSuffix(url, "/") {
		url += "/"
	}
	return url
}
