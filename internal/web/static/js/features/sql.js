// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, state, toast, request, fail, confirmBox, renderTable, switchTab, currentConn } = D;

  async function loadTree() {
    const c = currentConn();
    if (!c || c.type === "redis") { $("schemaTree").innerHTML = '<div class="muted" style="padding:10px">请选择 SQL 连接</div>'; return; }
    try {
      state.schemas = await request(`/connections/${encodeURIComponent(c.id)}/schemas`);
      if (!state.schemas.some(s => s.name === state.schema)) state.schema = state.schemas[0]?.name || "";
      $("schemaTree").innerHTML = state.schemas.map(s =>
        `<div class="schema">${esc(s.name)}</div><div data-schema="${esc(s.name)}"></div>`).join("");
      for (const s of state.schemas) await loadTablesFor(s.name, true);
    } catch (e) { fail(e); }
  }

  async function loadTablesFor(schema, appendToTree) {
    const c = currentConn();
    if (!c) return [];
    try {
      const tables = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables`);
      if (appendToTree) {
        const target = $("schemaTree").querySelector(`[data-schema="${CSS.escape(schema)}"]`);
        if (target) target.innerHTML = tables.map(t =>
          `<button class="table" data-table="${esc(t.name)}" data-schema="${esc(schema)}">${esc(t.name)}</button>`).join("");
      }
      if (schema === state.schema) state.tables = tables;
      return tables;
    } catch (e) { fail(e); return []; }
  }

  async function runSQL(force) {
    const c = currentConn();
    if (!c || c.type === "redis") { toast("请先选择一个 SQL 连接", "error"); return; }
    const sql = $("sqlInput").value.trim();
    if (!sql) { toast("请输入 SQL", "error"); return; }
    try {
      const data = await request(`/connections/${encodeURIComponent(c.id)}/query`, {
        method: "POST",
        body: { sql, multi: $("chkMulti").checked, force: !!force }
      });
      const results = data.results || [];
      $("sqlResult").className = "table-wrap";
      $("sqlResult").innerHTML = results.map((r, i) =>
        `<div class="result-head"><strong>#${i + 1}</strong><span class="muted">${r.duration_ms.toFixed(2)} ms · ${r.rows.length} 行${r.columns.length ? "" : " · 影响 " + r.affected + " 行"}</span></div>` +
        `<div data-ri="${i}"></div>`).join("");
      results.forEach((r, i) => renderTable($("sqlResult").querySelector(`[data-ri="${i}"]`), r.columns, r.rows));
      $("sqlMeta").textContent = `${results.length} 个结果集`;
    } catch (e) {
      if (e.code === "confirmation_required") {
        if (await confirmBox("该 SQL 包含危险语句，确定执行吗？\n\n" + sql, "危险操作确认")) return runSQL(true);
        return;
      }
      fail(e);
    }
  }

  function init() {
    $("btnRefreshTree").addEventListener("click", loadTree);
    $("schemaTree").addEventListener("click", e => {
      const b = e.target.closest("button[data-table]");
      if (!b) return;
      const c = currentConn();
      const schema = b.dataset.schema, table = b.dataset.table;
      const q = (c.type === "mysql" ? "`" : '"');
      $("sqlInput").value = `SELECT * FROM ${q}${schema}${q}.${q}${table}${q} LIMIT 100;`;
      switchTab("sql");
    });
    $("btnRunSQL").addEventListener("click", () => runSQL(false));
    $("sqlInput").addEventListener("keydown", e => {
      if (e.ctrlKey && e.key === "Enter") { e.preventDefault(); runSQL(false); }
    });
  }

  D.loadTree = loadTree;
  D.loadTablesFor = loadTablesFor;
  D.initSQL = init;
})(window.DBM);
