// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, state, toast, request, fail, renderTable, currentConn } = D;

  async function loadBrowserSchemas() {
    const c = currentConn();
    if (!c || c.type === "redis") return;
    try {
      state.schemas = await request(`/connections/${encodeURIComponent(c.id)}/schemas`);
      $("brSchema").innerHTML = state.schemas.map(s => `<option value="${esc(s.name)}">${esc(s.name)}</option>`).join("");
      state.schema = state.schemas[0]?.name || "";
      state.brOffset = 0;
      await loadBrowserTables();
    } catch (e) { fail(e); }
  }

  async function loadBrowserTables() {
    const c = currentConn();
    if (!c || c.type === "redis") return;
    const schema = $("brSchema").value || state.schema;
    try {
      state.tables = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables`);
      const prev = $("brTable").value;
      $("brTable").innerHTML = state.tables.map(t => `<option value="${esc(t.name)}">${esc(t.name)}</option>`).join("");
      if (prev && state.tables.some(t => t.name === prev)) $("brTable").value = prev;
      else $("brTable").value = state.tables[0]?.name || "";
      state.brOffset = 0;
      if ($("brTable").value) {
        await D.loadRows();
      } else {
        $("brTitle").textContent = `${schema} — 数据`;
        $("brMeta").textContent = "0 张表";
        $("brResult").className = "table-wrap empty";
        $("brResult").textContent = "该库暂无表";
      }
    } catch (e) { fail(e); }
  }

  async function loadRows() {
    const c = currentConn();
    const table = $("brTable").value;
    if (!c || c.type === "redis") return;
    if (!table) {
      $("brResult").className = "table-wrap empty";
      $("brResult").textContent = "该库暂无表";
      return;
    }
    const schema = $("brSchema").value || "";
    try {
      const r = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables/${encodeURIComponent(table)}/rows?limit=${state.brLimit}&offset=${state.brOffset}`);
      $("brTitle").textContent = `${schema}.${table} — 数据`;
      $("brMeta").textContent = `${r.rows.length} 行 · ${r.duration_ms.toFixed(2)} ms`;
      $("brPage").textContent = `offset ${state.brOffset}`;
      $("brResult").className = "table-wrap";
      renderTable($("brResult"), r.columns, r.rows);
    } catch (e) { fail(e); }
  }

  async function loadSchemaInfo() {
    const c = currentConn();
    const table = $("brTable").value;
    if (!c || c.type === "redis" || !table) return;
    const schema = $("brSchema").value || "";
    try {
      const s = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables/${encodeURIComponent(table)}/columns`);
      $("brTitle").textContent = `${schema}.${table} — 表结构`;
      $("brMeta").textContent = `${s.columns.length} 列 · ${s.indexes.length} 索引 · ${s.foreign_keys.length} 外键`;
      let html = "<h4>列</h4><table><thead><tr><th>名称</th><th>类型</th><th>可空</th><th>默认</th><th>主键</th></tr></thead><tbody>" +
        s.columns.map(c => `<tr><td>${esc(c.name)}</td><td>${esc(c.type)}</td><td>${c.nullable ? "YES" : "NO"}</td><td>${esc(c.default)}</td><td>${c.pk ? "PK" : ""}</td></tr>`).join("") + "</tbody></table>";
      if (s.indexes.length) html += "<h4>索引</h4><table><thead><tr><th>名称</th><th>列</th><th>唯一</th></tr></thead><tbody>" +
        s.indexes.map(i => `<tr><td>${esc(i.name)}</td><td>${esc((i.columns || []).join(", "))}</td><td>${i.unique ? "YES" : "NO"}</td></tr>`).join("") + "</tbody></table>";
      if (s.foreign_keys.length) html += "<h4>外键</h4><table><thead><tr><th>名称</th><th>列</th><th>引用表</th><th>引用列</th></tr></thead><tbody>" +
        s.foreign_keys.map(f => `<tr><td>${esc(f.name)}</td><td>${esc((f.columns || []).join(", "))}</td><td>${esc(f.ref_table)}</td><td>${esc((f.ref_columns || []).join(", "))}</td></tr>`).join("") + "</tbody></table>";
      $("brResult").innerHTML = html;
      $("brResult").className = "table-wrap";
    } catch (e) { fail(e); }
  }

  function init() {
    $("brSchema").addEventListener("change", () => { state.brOffset = 0; loadBrowserTables(); });
    $("brTable").addEventListener("change", () => { state.brOffset = 0; D.loadRows(); });
    $("btnLoadRows").addEventListener("click", () => { state.brOffset = 0; D.loadRows(); });
    $("btnLoadSchema").addEventListener("click", loadSchemaInfo);
    $("btnPrevPage").addEventListener("click", () => { state.brOffset = Math.max(0, state.brOffset - state.brLimit); D.loadRows(); });
    $("btnNextPage").addEventListener("click", () => { state.brOffset += state.brLimit; D.loadRows(); });
  }

  D.loadBrowserSchemas = loadBrowserSchemas;
  D.loadBrowserTables = loadBrowserTables;
  D.loadRows = loadRows;
  D.loadSchemaInfo = loadSchemaInfo;
  D.initBrowser = init;
})(window.DBM);
