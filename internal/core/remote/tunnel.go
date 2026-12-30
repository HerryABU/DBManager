// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"golang.org/x/crypto/ssh"
)

// TunnelInfo is the public view of an active SSH port forwarding.
type TunnelInfo struct {
	ID         string    `json:"id"`
	ConnID     string    `json:"conn_id"`
	TargetHost string    `json:"target_host"`
	TargetPort int       `json:"target_port"`
	LocalPort  int       `json:"local_port"`
	CreatedAt  time.Time `json:"created_at"`
}

type tunnel struct {
	TunnelInfo
	listener net.Listener
	client   *ssh.Client
}

// TunnelManager owns local SSH port forwardings for remote database services.
type TunnelManager struct {
	mu      sync.Mutex
	tunnels map[string]*tunnel
}

// NewTunnelManager creates an empty tunnel registry.
func NewTunnelManager() *TunnelManager {
	return &TunnelManager{tunnels: map[string]*tunnel{}}
}

// Start opens (or reuses) a local 127.0.0.1 tunnel to a remote database endpoint.
func (m *TunnelManager) Start(ctx context.Context, c model.Connection, targetHost string, targetPort int) (TunnelInfo, error) {
	if targetHost == "" {
		targetHost = "127.0.0.1"
	}
	if targetPort <= 0 || targetPort > 65535 {
		return TunnelInfo{}, fmt.Errorf("invalid target port: %d", targetPort)
	}
	id := fmt.Sprintf("%s:%s:%d", c.ID, targetHost, targetPort)
	m.mu.Lock()
	if existing, ok := m.tunnels[id]; ok {
		info := existing.TunnelInfo
		m.mu.Unlock()
		return info, nil
	}
	m.mu.Unlock()

	cl, err := Dial(ctx, c)
	if err != nil {
		return TunnelInfo{}, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = cl.Close()
		return TunnelInfo{}, err
	}
	localPort := ln.Addr().(*net.TCPAddr).Port
	t := &tunnel{
		TunnelInfo: TunnelInfo{
			ID: id, ConnID: c.ID, TargetHost: targetHost,
			TargetPort: targetPort, LocalPort: localPort, CreatedAt: time.Now(),
		},
		listener: ln, client: cl,
	}
	m.mu.Lock()
	m.tunnels[id] = t
	m.mu.Unlock()
	go serveTunnel(t)
	return t.TunnelInfo, nil
}

func serveTunnel(t *tunnel) {
	target := net.JoinHostPort(t.TargetHost, strconv.Itoa(t.TargetPort))
	for {
		local, err := t.listener.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			defer conn.Close()
			remote, err := t.client.Dial("tcp", target)
			if err != nil {
				return
			}
			defer remote.Close()
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(remote, conn); done <- struct{}{} }()
			go func() { _, _ = io.Copy(conn, remote); done <- struct{}{} }()
			<-done
		}(local)
	}
}

// Stop closes one tunnel by ID.
func (m *TunnelManager) Stop(id string) error {
	m.mu.Lock()
	t, ok := m.tunnels[id]
	if ok {
		delete(m.tunnels, id)
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("tunnel not found: %s", id)
	}
	_ = t.listener.Close()
	return t.client.Close()
}

// StopByPort closes the tunnel listening on localPort.
func (m *TunnelManager) StopByPort(localPort int) error {
	m.mu.Lock()
	id := ""
	for _, t := range m.tunnels {
		if t.LocalPort == localPort {
			id = t.ID
			break
		}
	}
	m.mu.Unlock()
	if id == "" {
		return fmt.Errorf("tunnel not found on port %d", localPort)
	}
	return m.Stop(id)
}

// List returns snapshots of active tunnels.
func (m *TunnelManager) List() []TunnelInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TunnelInfo, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		out = append(out, t.TunnelInfo)
	}
	return out
}

// CloseAll releases every active tunnel.
func (m *TunnelManager) CloseAll() {
	m.mu.Lock()
	all := make([]*tunnel, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		all = append(all, t)
	}
	m.tunnels = map[string]*tunnel{}
	m.mu.Unlock()
	for _, t := range all {
		_ = t.listener.Close()
		_ = t.client.Close()
	}
}
