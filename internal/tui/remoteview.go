// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/remote"
	tea "github.com/charmbracelet/bubbletea"
)

type remoteItem struct {
	kind  string // "service" | "file"
	label string
	port  int
	path  string
}

func (m *tuiModel) startRemote() {
	c, ok := m.current()
	if !ok || c.Type != model.TypeSSH {
		m.setStatus("请先选择 SSH 远程主机连接", true)
		return
	}
	m.remoteMode = true
	m.remoteRes = nil
	m.remoteItems = nil
	m.remoteCursor = 0
	m.remoteDir.SetValue("")
	m.remoteDir.Focus()
	m.setStatus("输入扫描目录（可空）后按 Enter 扫描，↑↓ 选择，Enter 连接/拉取，Esc 返回", false)
}

func (m *tuiModel) runRemoteScan() {
	c, ok := m.current()
	if !ok || c.Type != model.TypeSSH {
		return
	}
	roots := strings.Split(m.remoteDir.Value(), ",")
	opt := remote.Options{MaxDepth: 4, MaxFiles: 100}
	for _, r := range roots {
		if s := strings.TrimSpace(r); strings.HasPrefix(s, "/") {
			opt.Roots = append(opt.Roots, s)
		}
	}
	res, err := remote.Scan(context.Background(), c, opt)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.remoteRes = &res
	m.remoteItems = nil
	for _, s := range res.Services {
		m.remoteItems = append(m.remoteItems, remoteItem{
			kind: "service", port: s.Port,
			label: fmt.Sprintf("[服务] %s %s:%d %s", s.Name, s.Bind, s.Port,
				map[bool]string{true: "需隧道", false: "可直连"}[s.TunnelRequired]),
		})
	}
	for _, f := range res.Files {
		m.remoteItems = append(m.remoteItems, remoteItem{
			kind: "file", path: f.Path,
			label: fmt.Sprintf("[文件] %s (%d B)", f.Path, f.Size),
		})
	}
	m.setStatus(fmt.Sprintf("扫描完成：%d 软件 / %d 端口 / %d 文件", len(res.Software), len(res.Services), len(res.Files)), false)
}

func (m *tuiModel) activateRemoteItem() {
	c, ok := m.current()
	if !ok || m.remoteCursor < 0 || m.remoteCursor >= len(m.remoteItems) {
		return
	}
	item := m.remoteItems[m.remoteCursor]
	switch item.kind {
	case "service":
		t, err := m.mgr.Tunnels.Start(context.Background(), c, "127.0.0.1", item.port)
		if err != nil {
			m.setStatus(err.Error(), true)
			return
		}
		typ := inferPortType(item.port)
		conn, err := m.mgr.Add(model.Connection{
			Name: fmt.Sprintf("%s-%s:%d", c.Name, typ, item.port),
			Type: typ, Host: "127.0.0.1", Port: t.LocalPort,
		})
		if err != nil {
			m.setStatus(err.Error(), true)
			return
		}
		m.setStatus(fmt.Sprintf("隧道 127.0.0.1:%d -> %s:%d，已添加连接 %s", t.LocalPort, c.Host, item.port, conn.Name), false)
		m.reloadConns()
	case "file":
		name := strings.TrimSuffix(filepath.Base(item.path), filepath.Ext(item.path))
		local := filepath.Join(m.cfg.DataDir, "remote_files", filepath.Base(item.path))
		n, err := remote.FetchFile(context.Background(), c, item.path, local)
		if err != nil {
			m.setStatus(err.Error(), true)
			return
		}
		conn, err := m.mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: local})
		if err != nil {
			m.setStatus(err.Error(), true)
			return
		}
		m.setStatus(fmt.Sprintf("已拉取 %d B -> %s，连接 %s", n, local, conn.Name), false)
		m.reloadConns()
	}
}

func inferPortType(port int) string {
	switch port {
	case 3306, 3307:
		return model.TypeMySQL
	case 5432, 5433:
		return model.TypePostgres
	case 6379, 6380:
		return model.TypeRedis
	default:
		return model.TypeMySQL
	}
}

func (m *tuiModel) updateRemote(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.remoteMode = false
		m.remoteDir.Blur()
		m.setStatus("", false)
		return m, nil
	case "up", "k":
		if m.remoteCursor > 0 {
			m.remoteCursor--
		}
		return m, nil
	case "down", "j":
		if m.remoteCursor < len(m.remoteItems)-1 {
			m.remoteCursor++
		}
		return m, nil
	case "enter":
		if m.remoteRes == nil {
			m.runRemoteScan()
		} else {
			m.activateRemoteItem()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.remoteDir, cmd = m.remoteDir.Update(msg)
	return m, cmd
}

func (m *tuiModel) remoteView() string {
	var b strings.Builder
	b.WriteString(accentStyle.Render("远程服务器扫描") + "  " + dimStyle.Render("(Enter 扫描/连接 · ↑↓ 选择 · Esc 返回)") + "\n")
	b.WriteString("目录(可空): " + m.remoteDir.View() + "\n")
	if m.remoteRes == nil {
		b.WriteString("\n" + dimStyle.Render("按 Enter 扫描数据库软件、端口与文件"))
	} else {
		res := m.remoteRes
		b.WriteString(fmt.Sprintf("\n主机: %s@%s (%s)\n", res.Host.User, res.Host.Hostname, res.Host.OS))
		b.WriteString(accentStyle.Render("软件与服务") + "\n")
		for _, s := range res.Software {
			line := fmt.Sprintf("  %-10s %-8s %s", s.Name, map[bool]string{true: "运行中", false: "未运行"}[s.Running], s.Binary+s.ExecStart)
			b.WriteString(line + "\n")
		}
		if len(res.ConfigFiles) > 0 {
			b.WriteString(dimStyle.Render("配置: "+strings.Join(res.ConfigFiles, ", ")) + "\n")
		}
		b.WriteString("\n" + accentStyle.Render("可连接条目") + "\n")
		for i, item := range m.remoteItems {
			if i == m.remoteCursor {
				b.WriteString(selStyle.Render("> "+item.label) + "\n")
			} else {
				b.WriteString("  " + item.label + "\n")
			}
		}
	}
	return boxStyle.Width(m.width - 4).Height(m.height - 8).Render(b.String())
}
