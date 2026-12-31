// SPDX-License-Identifier: AGPL-3.0-or-later

package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ErrAlreadyRunning is returned when a live process already owns the PID file.
var ErrAlreadyRunning = errors.New("daemon already running")

// Status describes whether the background process is alive.
type Status struct {
	Running bool   `json:"running"`
	PID     int    `json:"pid,omitempty"`
	PIDFile string `json:"pid_file"`
	LogFile string `json:"log_file,omitempty"`
}

// Spawn starts bin with args detached from the current process/session,
// redirecting output to logFile and writing the child PID to pidFile.
func Spawn(bin string, args []string, pidFile, logFile string) (int, error) {
	if st, _ := StatusOf(pidFile); st.Running {
		return st.PID, ErrAlreadyRunning
	}
	if err := os.MkdirAll(dirOf(pidFile), 0o700); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dirOf(logFile), 0o700); err != nil {
		return 0, err
	}
	logf, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("open log file: %w", err)
	}
	defer logf.Close()
	cmd := exec.Command(bin, args...)
	cmd.Stdin = nil
	cmd.Stdout = logf
	cmd.Stderr = logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start daemon: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		return pid, err
	}
	return pid, nil
}

// StatusOf checks whether the PID recorded in pidFile is still alive.
func StatusOf(pidFile string) (Status, error) {
	st := Status{PIDFile: pidFile}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return st, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return st, nil
	}
	st.PID = pid
	st.Running = alive(pid)
	return st, nil
}

// Stop terminates the process recorded in pidFile and removes the PID file.
func Stop(pidFile string) (int, error) {
	st, err := StatusOf(pidFile)
	if err != nil {
		return 0, err
	}
	if !st.Running {
		_ = os.Remove(pidFile)
		return 0, fmt.Errorf("daemon is not running")
	}
	proc, err := os.FindProcess(st.PID)
	if err != nil {
		return st.PID, err
	}
	if err := terminate(proc); err != nil {
		return st.PID, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(st.PID) {
			_ = os.Remove(pidFile)
			return st.PID, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = proc.Kill()
	forceDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(forceDeadline) {
		if !alive(st.PID) {
			_ = os.Remove(pidFile)
			return st.PID, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return st.PID, fmt.Errorf("daemon pid %d did not exit in time", st.PID)
}

func dirOf(path string) string {
	idx := strings.LastIndexAny(path, `/\`)
	if idx < 0 {
		return "."
	}
	return path[:idx]
}
