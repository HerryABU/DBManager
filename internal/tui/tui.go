// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/HerryABU/DBManager/internal/core/scanner"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7aa2f7"))
	accentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#767e94"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#9ece6a"))
	selStyle    = lipgloss.NewStyle().Background(lipgloss.Color("#2a3b58")).Foreground(lipgloss.Color("#ffffff"))
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#3b4261")).Padding(0, 1)
)

const pageSize = 20

type tuiModel struct {
	cfg      *config.Config
	mgr      *connmgr.Manager
	view     string // conns | sql | redis
	conns    []model.Connection
	filtered []model.Connection
	cursor   int
	search   textinput.Model
	searchOn bool

	// SQL workspace
	schemas    []model.SchemaInfo
	tables     []model.TableInfo
	schemaIdx  int
	tableIdx   int
	sqlInput   textinput.Model
	results    []model.QueryResult
	resultPage int
	focus      int // 0=tree, 1=editor, 2=results

	// Connection add form
	adding  bool
	form    []textinput.Model
	formIdx int

	// Redis browser
	rKeys   []model.RedisKeyInfo
	rCursor uint64
	rIdx    int
	rValue  string
	rMeta   string
	rTTL    textinput.Model
	ttlEdit bool

	// Directory scan
	cfgScanRoots []string
	scanning     bool
	scanDir      textinput.Model
	scanFiles    []scanner.FileEntry
	scanCursor   int

	// Remote host scan
	remoteMode   bool
	remoteDir    textinput.Model
	remoteRes    *remote.ScanResult
	remoteItems  []remoteItem
	remoteCursor int

	discoverMode bool
	discoverRes  *discover.DiscoveryResult

	confirmText string
	confirmFn   func() string

	status   string
	isErr    bool
	showHelp bool
	width    int
	height   int
}

// Run launches the full-screen terminal UI.
func Run(cfg *config.Config, mgr *connmgr.Manager) error {
	m := newModel(cfg, mgr)
	p := tea.NewProgram(&m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func newModel(cfg *config.Config, mgr *connmgr.Manager) tuiModel {
	sqlIn := textinput.New()
	sqlIn.Placeholder = "SELECT * FROM ... (Enter 执行)"
	sqlIn.Prompt = "SQL> "
	search := textinput.New()
	search.Placeholder = "搜索连接名称..."
	search.Prompt = "/ "
	ttl := textinput.New()
	ttl.Placeholder = "秒数"
	ttl.Prompt = "TTL> "

	labels := []string{"名称", "类型 (sqlite/mysql/postgres/redis)", "主机", "端口", "用户", "密码", "数据库", "SQLite 文件路径"}
	form := make([]textinput.Model, len(labels))
	for i, l := range labels {
		f := textinput.New()
		f.Placeholder = l
		if i == 1 {
			f.SetValue("sqlite")
		}
		form[i] = f
	}
	scanDir := textinput.New()
	scanDir.Placeholder = "输入要扫描的目录"
	scanDir.Prompt = "DIR> "
	remoteDir := textinput.New()
	remoteDir.Placeholder = "远程扫描目录（可空，逗号分隔）"
	remoteDir.Prompt = "RDIR> "

	m := tuiModel{
		cfg: cfg, mgr: mgr, view: "conns", sqlInput: sqlIn, search: search,
		form: form, rTTL: ttl, scanDir: scanDir, cfgScanRoots: cfg.ScanRoots,
		remoteDir: remoteDir,
	}
	m.reloadConns()
	return m
}

func (m *tuiModel) reloadConns() {
	conns, err := m.mgr.List()
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.conns = conns
	m.applyFilter()
}

func (m *tuiModel) applyFilter() {
	q := strings.ToLower(m.search.Value())
	m.filtered = m.filtered[:0]
	for _, c := range m.conns {
		if q == "" || strings.Contains(strings.ToLower(c.Name), q) || strings.Contains(strings.ToLower(c.Type), q) {
			m.filtered = append(m.filtered, c)
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *tuiModel) current() (model.Connection, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return model.Connection{}, false
	}
	return m.filtered[m.cursor], true
}

func (m *tuiModel) setStatus(s string, isErr bool) {
	m.status = s
	m.isErr = isErr
}

func (m *tuiModel) openCurrent() {
	c, ok := m.current()
	if !ok {
		return
	}
	m.status = ""
	if c.Type == model.TypeRedis {
		m.view = "redis"
		m.loadRedisKeys(0)
		return
	}
	m.view = "sql"
	m.focus = 0
	m.results = nil
	m.resultPage = 0
	m.loadTree()
}

func (m *tuiModel) loadTree() {
	c, ok := m.current()
	if !ok || c.Type == model.TypeRedis {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := sqlengine.Open(ctx, c)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	defer db.Close()
	m.schemas, err = sqlengine.Schemas(ctx, db, c)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	if m.schemaIdx >= len(m.schemas) {
		m.schemaIdx = 0
	}
	schema := ""
	if m.schemaIdx < len(m.schemas) {
		schema = m.schemas[m.schemaIdx].Name
	}
	m.tables, err = sqlengine.Tables(ctx, db, c, schema)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	if m.tableIdx >= len(m.tables) {
		m.tableIdx = 0
	}
}

func (m *tuiModel) executeSQL(force bool) {
	c, ok := m.current()
	if !ok || c.Type == model.TypeRedis {
		return
	}
	q := strings.TrimSpace(m.sqlInput.Value())
	if q == "" {
		m.setStatus("请输入 SQL", true)
		return
	}
	for _, s := range sqlengine.SplitStatements(q) {
		if sqlengine.IsDangerous(s) && !force {
			m.confirmText = "检测到危险 SQL，确认执行？\n" + s
			m.confirmFn = func() string { m.executeSQL(true); return "" }
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sqlengine.Open(ctx, c)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	defer db.Close()
	m.results, err = m.mgr.Engine().Query(ctx, db, q, true)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.resultPage = 0
	m.focus = 2
	m.setStatus(fmt.Sprintf("执行完成：%d 个结果集", len(m.results)), false)
}

func (m *tuiModel) loadRedisKeys(next uint64) {
	c, ok := m.current()
	if !ok || c.Type != model.TypeRedis {
		return
	}
	keys, cursor, err := m.mgr.Redis().Keys(context.Background(), c, next, "*", 100)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.rKeys, m.rCursor, m.rIdx = keys, cursor, 0
	m.setStatus(fmt.Sprintf("SCAN 返回 %d 个 Key，cursor=%d", len(keys), cursor), false)
}

func (m *tuiModel) viewRedisKey() {
	c, ok := m.current()
	if !ok || m.rIdx < 0 || m.rIdx >= len(m.rKeys) {
		return
	}
	key := m.rKeys[m.rIdx].Key
	v, err := m.mgr.Redis().GetValue(context.Background(), c, key, 100)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.rMeta = fmt.Sprintf("%s · TTL %d", v.Type, v.TTL)
	m.rTTL.SetValue(strconv.FormatInt(v.TTL, 10))
	if v.Value != "" {
		m.rValue = v.Value
	} else {
		m.rValue = strings.Join(v.Items, "\n")
	}
	if v.Total > int64(len(v.Items)) {
		m.rValue += fmt.Sprintf("\n... 共 %d 项（仅显示前 %d 项）", v.Total, len(v.Items))
	}
}

func (m *tuiModel) submitForm() {
	c := model.Connection{
		Name:     strings.TrimSpace(m.form[0].Value()),
		Type:     strings.TrimSpace(m.form[1].Value()),
		Host:     strings.TrimSpace(m.form[2].Value()),
		Port:     atoi(m.form[3].Value()),
		User:     strings.TrimSpace(m.form[4].Value()),
		Password: m.form[5].Value(),
		Database: strings.TrimSpace(m.form[6].Value()),
		FilePath: strings.TrimSpace(m.form[7].Value()),
	}
	created, err := m.mgr.Add(c)
	if err != nil {
		m.setStatus(err.Error(), true)
		return
	}
	m.adding = false
	m.reloadConns()
	for i, x := range m.filtered {
		if x.ID == created.ID {
			m.cursor = i
		}
	}
	m.setStatus("已添加连接："+created.Name, false)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func (m *tuiModel) Init() tea.Cmd { return textinput.Blink }

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		k := msg.String()
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		if m.confirmText != "" {
			switch k {
			case "y", "enter":
				fn := m.confirmFn
				m.confirmText, m.confirmFn = "", nil
				if fn != nil {
					fn()
				}
			case "n", "esc":
				m.confirmText, m.confirmFn = "", nil
				m.setStatus("已取消", false)
			}
			return m, nil
		}
		if k == "?" {
			m.showHelp = !m.showHelp
			return m, nil
		}
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}

		if m.adding {
			return m.updateForm(msg)
		}
		if m.ttlEdit {
			return m.updateTTL(msg)
		}
		if m.searchOn {
			switch k {
			case "esc", "enter":
				m.searchOn = false
				m.search.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.applyFilter()
			return m, cmd
		}

		if m.scanning {
			return m.updateScan(msg)
		}
		if m.remoteMode {
			return m.updateRemote(msg)
		}
		if m.discoverMode {
			return m.updateDiscover(msg)
		}
		if k == "q" {
			return m, tea.Quit
		}
		if k == "esc" {
			if m.view != "conns" {
				m.view = "conns"
				m.search.Blur()
				m.setStatus("", false)
			}
			return m, nil
		}
		switch m.view {
		case "conns":
			return m.updateConns(msg)
		case "sql":
			return m.updateSQL(msg)
		case "redis":
			return m.updateRedis(msg)
		}
	}
	return m, nil
}

func (m *tuiModel) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "esc":
		m.adding = false
		return m, nil
	case "tab", "down":
		m.form[m.formIdx].Blur()
		m.formIdx = (m.formIdx + 1) % len(m.form)
		m.form[m.formIdx].Focus()
		return m, nil
	case "shift+tab", "up":
		m.form[m.formIdx].Blur()
		m.formIdx = (m.formIdx - 1 + len(m.form)) % len(m.form)
		m.form[m.formIdx].Focus()
		return m, nil
	case "enter":
		if m.formIdx == len(m.form)-1 {
			m.submitForm()
			return m, nil
		}
		m.form[m.formIdx].Blur()
		m.formIdx++
		m.form[m.formIdx].Focus()
		return m, nil
	}
	var cmd tea.Cmd
	m.form[m.formIdx], cmd = m.form[m.formIdx].Update(msg)
	return m, cmd
}

func (m *tuiModel) updateTTL(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.ttlEdit = false
		m.rTTL.Blur()
		return m, nil
	case "enter":
		c, ok := m.current()
		if ok && m.rIdx < len(m.rKeys) {
			secs := atoi(m.rTTL.Value())
			ttl := int64(secs)
			if secs <= 0 {
				ttl = -1
			}
			got, err := m.mgr.Redis().SetTTL(context.Background(), c, m.rKeys[m.rIdx].Key, ttl)
			if err != nil {
				m.setStatus(err.Error(), true)
			} else {
				m.setStatus(fmt.Sprintf("TTL 已设为 %d", got), false)
				m.viewRedisKey()
				m.loadRedisKeys(0)
			}
		}
		m.ttlEdit = false
		m.rTTL.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.rTTL, cmd = m.rTTL.Update(msg)
	return m, cmd
}

func (m *tuiModel) updateConns(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
	case "/":
		m.searchOn = true
		m.search.Focus()
		return m, nil
	case "enter":
		m.openCurrent()
	case "s":
		m.startScan()
	case "r":
		m.startRemote()
	case "g":
		m.startDiscover()
	case "a":
		m.adding = true
		m.formIdx = 0
		for i := range m.form {
			if i == 1 {
				m.form[i].SetValue("sqlite")
			} else {
				m.form[i].SetValue("")
			}
			m.form[i].Blur()
		}
		m.form[0].Focus()
		return m, nil
	case "t":
		if c, ok := m.current(); ok {
			err := m.mgr.Test(context.Background(), c.ID)
			if err != nil {
				m.setStatus("测试失败: "+err.Error(), true)
			} else {
				m.setStatus("连接成功: "+c.Name, false)
			}
		}
	case "d":
		if c, ok := m.current(); ok {
			m.confirmText = "确认删除连接「" + c.Name + "」？"
			m.confirmFn = func() string {
				if err := m.mgr.Delete(c.ID); err != nil {
					m.setStatus(err.Error(), true)
				} else {
					m.reloadConns()
					m.setStatus("已删除", false)
				}
				return ""
			}
		}
	}
	return m, nil
}

func (m *tuiModel) updateSQL(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "tab" || k == "shift+tab" {
		if k == "tab" {
			m.focus = (m.focus + 1) % 3
		} else {
			m.focus = (m.focus + 2) % 3
		}
		if m.focus == 1 {
			m.sqlInput.Focus()
		} else {
			m.sqlInput.Blur()
		}
		return m, nil
	}
	switch m.focus {
	case 0: // tree
		switch k {
		case "left", "h":
			if m.schemaIdx > 0 {
				m.schemaIdx--
				m.tableIdx = 0
				m.loadTree()
			}
		case "right", "l":
			if m.schemaIdx < len(m.schemas)-1 {
				m.schemaIdx++
				m.tableIdx = 0
				m.loadTree()
			}
		case "up", "k":
			if m.tableIdx > 0 {
				m.tableIdx--
			}
		case "down", "j":
			if m.tableIdx < len(m.tables)-1 {
				m.tableIdx++
			}
		case "enter":
			if m.tableIdx < len(m.tables) && m.schemaIdx < len(m.schemas) {
				schema := m.schemas[m.schemaIdx].Name
				table := m.tables[m.tableIdx].Name
				q := `"`
				if c, ok := m.current(); ok && c.Type == model.TypeMySQL {
					q = "`"
				}
				m.sqlInput.SetValue(fmt.Sprintf("SELECT * FROM %s%s%s.%s%s%s LIMIT 100;", q, schema, q, q, table, q))
				m.focus = 1
				m.sqlInput.Focus()
			}
		}
	case 1: // editor
		if k == "enter" {
			m.executeSQL(false)
			return m, nil
		}
		var cmd tea.Cmd
		m.sqlInput, cmd = m.sqlInput.Update(msg)
		return m, cmd
	case 2: // results
		switch k {
		case "pgdown", "right":
			m.resultPage++
		case "pgup", "left":
			if m.resultPage > 0 {
				m.resultPage--
			}
		}
	}
	return m, nil
}

func (m *tuiModel) updateRedis(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.rIdx > 0 {
			m.rIdx--
		}
	case "down", "j":
		if m.rIdx < len(m.rKeys)-1 {
			m.rIdx++
		}
	case "enter":
		m.viewRedisKey()
	case "n":
		m.loadRedisKeys(m.rCursor)
	case "t":
		m.ttlEdit = true
		m.rTTL.Focus()
		return m, nil
	case "c":
		c, ok := m.current()
		if ok && m.rIdx < len(m.rKeys) {
			_, err := m.mgr.Redis().SetTTL(context.Background(), c, m.rKeys[m.rIdx].Key, -1)
			if err != nil {
				m.setStatus(err.Error(), true)
			} else {
				m.setStatus("TTL 已清除", false)
				m.viewRedisKey()
			}
		}
	case "d":
		if c, ok := m.current(); ok && m.rIdx < len(m.rKeys) {
			key := m.rKeys[m.rIdx].Key
			m.confirmText = "确认删除 Key: " + key + " ？"
			m.confirmFn = func() string {
				_, err := m.mgr.Redis().Delete(context.Background(), c, []string{key}, true)
				if err != nil {
					m.setStatus(err.Error(), true)
				} else {
					m.setStatus("已删除 "+key, false)
					m.loadRedisKeys(0)
				}
				return ""
			}
		}
	}
	return m, nil
}

func (m *tuiModel) View() string {
	if m.width == 0 {
		return "DBManager TUI 正在启动..."
	}
	var body string
	switch {
	case m.discoverMode:
		body = m.discoverView()
	case m.remoteMode:
		body = m.remoteView()
	case m.scanning:
		body = m.scanView()
	case m.showHelp:
		body = m.helpView()
	case m.adding:
		body = m.formView()
	case m.confirmText != "":
		body = m.confirmView()
	default:
		switch m.view {
		case "conns":
			body = m.connsView()
		case "sql":
			body = m.sqlView()
		case "redis":
			body = m.redisView()
		}
	}
	footer := dimStyle.Render("Tab 切焦点 · Enter 执行/进入 · Esc 返回 · / 搜索 · ? 帮助 · q 退出")
	if m.status != "" {
		style := okStyle
		if m.isErr {
			style = errStyle
		}
		footer = style.Render(m.status) + "\n" + footer
	}
	return titleStyle.Render("DBManager TUI") + "  " + dimStyle.Render("["+m.view+"]") + "\n\n" + body + "\n\n" + footer
}

func (m *tuiModel) connsView() string {
	if m.searchOn {
		return boxStyle.Width(m.width - 4).Render("搜索连接：\n" + m.search.View())
	}
	var b strings.Builder
	b.WriteString(accentStyle.Render("连接列表") + "  " + dimStyle.Render("(a 新增 / s 目录扫描 / r 远程扫描 / g 自动探测 / t 测试 / d 删除 / Enter 进入)") + "\n")
	if len(m.filtered) == 0 {
		b.WriteString(dimStyle.Render("暂无连接，按 a 新建"))
	}
	for i, c := range m.filtered {
		line := fmt.Sprintf("%-22s %-10s %s", c.Name, c.Type, endpointShort(c))
		if i == m.cursor {
			b.WriteString(selStyle.Render("> "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	return boxStyle.Width(m.width - 4).Render(b.String())
}

func (m *tuiModel) formView() string {
	var b strings.Builder
	b.WriteString(accentStyle.Render("新建连接") + "  " + dimStyle.Render("(Tab 下一项 / Enter 提交 / Esc 取消)") + "\n\n")
	labels := []string{"名称", "类型", "主机", "端口", "用户", "密码", "数据库", "SQLite 文件路径"}
	for i, f := range m.form {
		prefix := "  "
		if i == m.formIdx {
			prefix = "> "
		}
		b.WriteString(prefix + fmt.Sprintf("%-16s", labels[i]) + f.View() + "\n")
	}
	return boxStyle.Width(m.width - 4).Render(b.String())
}

func (m *tuiModel) confirmView() string {
	return boxStyle.Width(m.width - 4).Render(
		errStyle.Render("确认操作") + "\n\n" + m.confirmText + "\n\n" + dimStyle.Render("y/Enter 确认 · n/Esc 取消"))
}

func (m *tuiModel) sqlView() string {
	leftWidth := 26
	var tree strings.Builder
	tree.WriteString(accentStyle.Render("Schema / 表") + "\n")
	if m.schemaIdx < len(m.schemas) {
		tree.WriteString(fmt.Sprintf("[%d/%d] %s\n", m.schemaIdx+1, len(m.schemas), m.schemas[m.schemaIdx].Name))
	}
	for i, t := range m.tables {
		line := t.Name
		if i == m.tableIdx && m.focus == 0 {
			tree.WriteString(selStyle.Render("> "+line) + "\n")
		} else {
			tree.WriteString("  " + line + "\n")
		}
	}
	if len(m.tables) == 0 {
		tree.WriteString(dimStyle.Render("(无表)"))
	}
	left := boxStyle.Width(leftWidth).Height(16).Render(tree.String())

	var right strings.Builder
	label := func(s string) string {
		if m.focus == 1 {
			return accentStyle.Render(s)
		}
		return dimStyle.Render(s)
	}
	right.WriteString(label("SQL 输入 (Enter 执行)") + "\n" + m.sqlInput.View() + "\n")
	right.WriteString(label("结果 (PgUp/PgDn 翻页)") + "\n")
	right.WriteString(m.renderResults(m.width - leftWidth - 10))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "\n", boxStyle.Width(m.width-leftWidth-8).Height(16).Render(right.String()))
}

func (m *tuiModel) renderResults(maxWidth int) string {
	if len(m.results) == 0 {
		return dimStyle.Render("尚无结果")
	}
	var b strings.Builder
	start := m.resultPage * pageSize
	total := 0
	for ri, r := range m.results {
		b.WriteString(fmt.Sprintf("结果集 #%d: %d 行, %.2f ms\n", ri+1, len(r.Rows), r.DurationMs))
		if len(r.Columns) == 0 {
			b.WriteString(fmt.Sprintf("影响行数: %d\n", r.Affected))
			continue
		}
		total = len(r.Rows)
		end := start + pageSize
		if end > len(r.Rows) {
			end = len(r.Rows)
		}
		b.WriteString("  " + strings.Join(r.Columns, " | ") + "\n")
		for i := start; i < end; i++ {
			cells := make([]string, len(r.Columns))
			for j := range cells {
				if j < len(r.Rows[i]) {
					cells[j] = fmt.Sprint(r.Rows[i][j])
				} else {
					cells[j] = ""
				}
			}
			b.WriteString("  " + strings.Join(cells, " | ") + "\n")
		}
	}
	if total > pageSize {
		b.WriteString(dimStyle.Render(fmt.Sprintf("第 %d/%d 页", m.resultPage+1, (total+pageSize-1)/pageSize)))
	}
	s := b.String()
	maxChars := maxWidth * 2
	if len([]rune(s)) > maxChars {
		r := []rune(s)[:maxChars]
		return string(r) + "..."
	}
	return s
}

func (m *tuiModel) redisView() string {
	var list strings.Builder
	list.WriteString(accentStyle.Render("Redis Keys") + fmt.Sprintf(" (%d, cursor %d)", len(m.rKeys), m.rCursor) + "\n")
	for i, k := range m.rKeys {
		line := fmt.Sprintf("%s [%s ttl=%d]", k.Key, k.Type, k.TTL)
		if i == m.rIdx {
			list.WriteString(selStyle.Render("> "+line) + "\n")
		} else {
			list.WriteString("  " + line + "\n")
		}
	}
	if len(m.rKeys) == 0 {
		list.WriteString(dimStyle.Render("(无 Key)"))
	}
	left := boxStyle.Width(40).Height(16).Render(list.String())

	var right strings.Builder
	right.WriteString(accentStyle.Render("键值详情") + " " + dimStyle.Render(m.rMeta) + "\n")
	right.WriteString(m.rValue + "\n\n")
	if m.ttlEdit {
		right.WriteString(accentStyle.Render("设置 TTL (Enter 保存 / Esc 取消)") + "\n" + m.rTTL.View())
	} else {
		right.WriteString(dimStyle.Render("Enter 查看 · n 下一页 · t 设 TTL · c 清 TTL · d 删除"))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "\n", boxStyle.Width(m.width-46).Height(16).Render(right.String()))
}

func (m *tuiModel) helpView() string {
	return boxStyle.Width(m.width - 4).Render(
		accentStyle.Render("快捷键") + "\n\n" +
			"Tab / Shift+Tab   切换焦点\n" +
			"Enter             执行 / 进入 / 提交\n" +
			"Esc               返回上一级\n" +
			"/                 搜索连接\n" +
			"a / s / r / g      新增 / 本地扫描 / 远程扫描 / 自动探测\n" +
			"t / d              测试 / 删除连接\n" +
			"← / →             切换 schema\n" +
			"PgUp / PgDn       结果集翻页\n" +
			"n / t / c / d      Redis 下一页 / 设 TTL / 清 TTL / 删除\n" +
			"q / Ctrl+C        退出\n\n" + dimStyle.Render("按任意键返回"))
}

func endpointShort(c model.Connection) string {
	switch c.Type {
	case model.TypeSQLite:
		return c.FilePath
	case model.TypeRedis:
		return fmt.Sprintf("%s:%d/%d", c.Host, c.Port, c.RedisDB)
	default:
		return fmt.Sprintf("%s:%d/%s", c.Host, c.Port, c.Database)
	}
}
