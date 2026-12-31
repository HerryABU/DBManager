// SPDX-License-Identifier: AGPL-3.0-or-later

package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestStatusOfCurrentProcess(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "test.pid")
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := StatusOf(pidFile)
	if err != nil || !st.Running || st.PID != os.Getpid() {
		t.Fatalf("status: %+v %v", st, err)
	}
	if _, err := os.Stat(pidFile); err != nil {
		t.Fatal(err)
	}
}

func TestSpawnAndStop(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	logFile := filepath.Join(dir, "child.log")
	bin, args := "sleep", []string{"30"}
	if runtime.GOOS == "windows" {
		bin, args = "ping", []string{"-n", "30", "127.0.0.1"}
	}
	pid, err := Spawn(bin, args, pidFile, logFile)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if pid <= 0 {
		t.Fatal("invalid pid")
	}
	st, err := StatusOf(pidFile)
	if err != nil || !st.Running || st.PID != pid {
		t.Fatalf("expected running child: %+v %v", st, err)
	}
	if _, err := Spawn(bin, args, pidFile, logFile); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning, got %v", err)
	}
	stopped, err := Stop(pidFile)
	if err != nil || stopped != pid {
		t.Fatalf("stop: %d %v", stopped, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := StatusOf(pidFile); !st.Running {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("child still alive after stop")
}
