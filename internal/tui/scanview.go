// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *tuiModel) startScan() {
	dir, err := os.UserHomeDir()
	if err != nil || dir == "" {
		dir = "."
	}
	m.scanDir.SetValue(dir)
	m.scanDir.Focus()
	m.scanning = true
	m.scanFiles = nil
	m.scanCursor = 0
	m.setStatus("输入目录后按 Enter 扫描，↑↓ 选择，Enter 导入", false)
}

func (m *tuiModel) runScan() {
	dir := strings.TrimSpace(m.scanDir.Value())
	if dir == "" {
		m.setStatus("请输入目录", true)
		return
	}
	res, err := scanner.Scan(context.Background(), scanner.Options{
		Root: dir, MaxDepth: 3, MaxFiles: 200,
		AllowedRoots: m.cfgScanRoots,
		Connected:    scanner.ConnectedPaths(m.conns),
	})
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.scanFiles = res.Files
	m.scanCursor = 0
	m.setStatus(fmt.Sprintf("扫描 %s：%d 个文件%s", res.Root, len(res.Files),
		map[bool]string{true: "（已截断）", false: ""}[res.Truncated]), false)
}

func (m *tuiModel) importSelectedScan() {
	if m.scanCursor < 0 || m.scanCursor >= len(m.scanFiles) {
		return
	}
	f := m.scanFiles[m.scanCursor]
	id := f.ConnID
	if id == "" {
		name := strings.TrimSuffix(f.Name, f.Ext)
		c, err := m.mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: f.Path})
		if err != nil {
			m.setStatus(err.Error(), true)
			return
		}
		id = c.ID
		m.setStatus("已导入："+f.Name, false)
	}
	m.scanning = false
	m.scanDir.Blur()
	m.reloadConns()
	for i, c := range m.filtered {
		if c.ID == id {
			m.cursor = i
			break
		}
	}
	m.openCurrent()
}

func (m *tuiModel) updateScan(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.scanning = false
		m.scanDir.Blur()
		m.setStatus("", false)
		return m, nil
	case "up", "k":
		if m.scanCursor > 0 {
			m.scanCursor--
		}
		return m, nil
	case "down", "j":
		if m.scanCursor < len(m.scanFiles)-1 {
			m.scanCursor++
		}
		return m, nil
	case "enter":
		if len(m.scanFiles) == 0 {
			m.runScan()
		} else {
			m.importSelectedScan()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.scanDir, cmd = m.scanDir.Update(msg)
	return m, cmd
}

func (m *tuiModel) scanView() string {
	var b strings.Builder
	b.WriteString(accentStyle.Render("目录扫描") + "  " + dimStyle.Render("(Enter 扫描/导入 · ↑↓ 选择 · Esc 返回)") + "\n")
	b.WriteString("目录: " + m.scanDir.View() + "\n\n")
	if len(m.scanFiles) == 0 {
		b.WriteString(dimStyle.Render("未扫描或无匹配数据库文件"))
	} else {
		for i, f := range m.scanFiles {
			flag := "新建"
			if f.Connected {
				flag = "已连接"
			}
			line := fmt.Sprintf("%-30s %10d B  %s  %s", f.Name, f.Size, flag, f.Path)
			if i == m.scanCursor {
				b.WriteString(selStyle.Render("> "+line) + "\n")
			} else {
				b.WriteString("  " + line + "\n")
			}
		}
	}
	return boxStyle.Width(m.width - 4).Height(m.height - 8).Render(b.String())
}
