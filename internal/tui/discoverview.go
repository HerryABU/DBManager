// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/discover"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *tuiModel) startDiscover() {
	conns, err := m.mgr.Credentials()
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	res, err := discover.Discover(context.Background(), true, conns)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.discoverRes = &res
	m.discoverMode = true
	m.setStatus(fmt.Sprintf("自动探测完成：软件 %d · 数据库 %d · 内容 %d（Esc 返回）",
		len(res.Software), len(res.Databases), len(res.Contents)), false)
}

func (m *tuiModel) updateDiscover(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "esc" {
		m.discoverMode = false
		return m, nil
	}
	return m, nil
}

func (m *tuiModel) discoverView() string {
	if m.discoverRes == nil {
		return boxStyle.Width(m.width - 4).Render("正在探测...")
	}
	res := m.discoverRes
	var b strings.Builder
	b.WriteString(accentStyle.Render("自动探测本机数据库") + "  " + dimStyle.Render("(Esc 返回)") + "\n")
	b.WriteString(accentStyle.Render("软件") + "\n")
	for _, s := range res.Software {
		b.WriteString(fmt.Sprintf("  %-10s %-40s %s\n", s.Name, s.Binary, s.DataDir))
	}
	b.WriteString("\n" + accentStyle.Render("数据目录中的数据库") + "\n")
	for i, d := range res.Databases {
		if i >= 12 {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  ... 共 %d 个", len(res.Databases))) + "\n")
			break
		}
		b.WriteString(fmt.Sprintf("  %-10s %-24s %s\n", d.Type, d.Name, d.Path))
	}
	b.WriteString("\n" + accentStyle.Render("自动查找内容") + "\n")
	for _, c := range res.Contents {
		b.WriteString(fmt.Sprintf("  %s (%s) %d 表 %s\n", c.Database, c.Type, len(c.Tables), c.Error))
		for _, t := range c.Tables {
			b.WriteString(fmt.Sprintf("    - %s (%d 行) %v\n", t.Name, len(t.Rows), t.Columns))
			for _, row := range t.Rows {
				cells := make([]string, len(t.Columns))
				for i := range cells {
					if i < len(row) {
						cells[i] = fmt.Sprint(row[i])
					}
				}
				b.WriteString("      " + strings.Join(cells, " | ") + "\n")
			}
		}
	}
	return boxStyle.Width(m.width - 4).Height(m.height - 8).Render(b.String())
}
