// SPDX-License-Identifier: AGPL-3.0-or-later
(function () {
  const BASE = (window.DBM_BASE || "/").replace(/\/$/, "");
  const api = (p) => BASE + "/api" + p;
  const $ = (id) => document.getElementById(id);
  const esc = (v) => String(v ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  const state = {
    conns: [], current: "", schemas: [], schema: "", tables: [],
    brLimit: 100, brOffset: 0, rdCursor: 0, rdKeys: [], rdSelected: ""
  };

  let toastTimer;
  function toast(msg, kind) {
    const el = $("toast");
    el.textContent = msg;
    el.className = "toast " + (kind || "");
    el.style.display = "block";
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.style.display = "none"; }, 4200);
  }

  async function request(path, opts = {}) {
    const res = await fetch(api(path), {
      method: opts.method || "GET",
      headers: opts.body ? { "Content-Type": "application/json" } : {},
      body: opts.body ? JSON.stringify(opts.body) : undefined
    });
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (_) { data = { message: text }; }
    if (!res.ok) {
      const e = new Error((data && data.message) || ("HTTP " + res.status));
      e.code = data && data.code;
      e.detail = data && data.detail;
      e.status = res.status;
      throw e;
    }
    return data;
  }

  function fail(e) {
    toast((e.message || "error") + (e.detail ? " — " + e.detail : ""), "error");
  }

  function confirmBox(text, title) {
    return new Promise(resolve => {
      $("confirmTitle").textContent = title || "确认操作";
      $("confirmText").textContent = text;
      $("confirmModal").style.display = "flex";
      const done = (v) => {
        $("confirmModal").style.display = "none";
        $("btnConfirmYes").removeEventListener("click", yes);
        $("btnConfirmNo").removeEventListener("click", no);
        resolve(v);
      };
      const yes = () => done(true);
      const no = () => done(false);
      $("btnConfirmYes").addEventListener("click", yes);
      $("btnConfirmNo").addEventListener("click", no);
    });
  }

  function currentConn() { return state.conns.find(c => c.id === state.current); }

  function renderTable(container, columns, rows) {
    if (!columns || !columns.length) {
      container.innerHTML = '<div class="empty">无返回列</div>';
      return;
    }
    let html = "<table><thead><tr>" + columns.map(c => "<th>" + esc(c) + "</th>").join("") + "</tr></thead><tbody>";
    for (const row of rows || []) {
      html += "<tr>" + columns.map((_, i) => "<td>" + esc(row[i]) + "</td>").join("") + "</tr>";
    }
    container.innerHTML = html + "</tbody></table>";
  }

  // ---- Connection management ----
  async function loadConnections() {
    try {
      state.conns = await request("/connections");
      const sel = $("connSelect");
      sel.innerHTML = '<option value="">-- 未选择 --</option>' +
        state.conns.map(c => '<option value="' + esc(c.id) + '">' + esc(c.name) + ' (' + esc(c.type) + ')</option>').join("");
      if (!state.conns.some(c => c.id === state.current)) state.current = "";
      sel.value = state.current;
      updateConnBadge();
      renderConnCards();
    } catch (e) { fail(e); }
  }

  function updateConnBadge() {
    const c = currentConn();
    $("connType").textContent = c ? c.type : "";
  }

  function renderConnCards() {
    const box = $("connList");
    if (!state.conns.length) {
      box.innerHTML = '<div class="card" style="padding:24px;color:var(--muted)">暂无连接，点击「新建连接」开始</div>';
      return;
    }
    box.innerHTML = state.conns.map(c => {
      const desc = c.type === "sqlite" ? c.file_path :
        c.type === "redis" ? `${c.host}:${c.port || 6379} db=${c.redis_db || 0}` :
        `${c.user || ""}@${c.host}:${c.port || ""}/${c.database || ""}`;
      return `<div class="card conn-card">
        <div class="title">${esc(c.name)} <span class="tag ${esc(c.type)}">${esc(c.type)}</span></div>
        <div class="meta">${esc(desc)}</div>
        <div class="actions">
          <button class="mini" data-act="use" data-id="${esc(c.id)}">选择</button>
          <button class="mini" data-act="test" data-id="${esc(c.id)}">测试</button>
          <button class="mini" data-act="edit" data-id="${esc(c.id)}">编辑</button>
          <button class="mini" data-act="del" data-id="${esc(c.id)}">删除</button>
        </div></div>`;
    }).join("");
  }

  function toggleFormFields(type) {
    document.querySelectorAll("#connForm .sql-only").forEach(el => el.style.display = (type === "mysql" || type === "postgres") ? "" : "none");
    document.querySelectorAll("#connForm .sqlite-only").forEach(el => el.style.display = type === "sqlite" ? "" : "none");
    document.querySelectorAll("#connForm .cred-only").forEach(el => el.style.display = (type === "mysql" || type === "postgres" || type === "redis") ? "" : "none");
    document.querySelectorAll("#connForm .redis-only").forEach(el => el.style.display = type === "redis" ? "" : "none");
  }

  function openConnModal(c) {
    $("connModalTitle").textContent = c ? "编辑连接" : "新建连接";
    $("fID").value = c ? c.id : "";
    $("fName").value = c ? c.name : "";
    $("fType").value = c ? c.type : "sqlite";
    $("fHost").value = c ? (c.host || "") : "127.0.0.1";
    $("fPort").value = c ? (c.port || "") : "";
    $("fUser").value = c ? (c.user || "") : "";
    $("fPassword").value = "";
    $("fDatabase").value = c ? (c.database || "") : "";
    $("fFilePath").value = c ? (c.file_path || "") : "";
    $("fSSLMode").value = c ? (c.ssl_mode || "") : "";
    $("fRedisDB").value = c ? (c.redis_db || 0) : 0;
    $("fTLS").checked = c ? !!c.tls : false;
    toggleFormFields($("fType").value);
    $("connModal").style.display = "flex";
  }

  async function saveConnection(payload) {
    const id = $("fID").value;
    try {
      if (id) await request("/connections/" + encodeURIComponent(id), { method: "PUT", body: payload });
      else await request("/connections", { method: "POST", body: payload });
      $("connModal").style.display = "none";
      toast("连接已保存", "ok");
      await loadConnections();
      if (!state.current && payload.name) {
        const found = state.conns.find(c => c.name === payload.name);
        if (found) selectConnection(found.id);
      }
    } catch (e) { fail(e); }
  }

  // ---- Tree / SQL ----
  function selectConnection(id) {
    state.current = id;
    state.schema = "";
    state.schemas = [];
    state.tables = [];
    $("connSelect").value = id;
    updateConnBadge();
    const c = currentConn();
    switchTab(c && c.type === "redis" ? "redis" : "sql");
    if (c && c.type === "redis") { scanRedis(); }
    else if (c) { loadTree(); loadBrowserSchemas(); }
  }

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
    if (!c) return;
    try {
      const tables = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables`);
      if (appendToTree) {
        const target = $("schemaTree").querySelector(`[data-schema="${CSS.escape(schema)}"]`);
        if (target) target.innerHTML = tables.map(t =>
          `<button class="table" data-table="${esc(t.name)}" data-schema="${esc(schema)}">${esc(t.name)}</button>`).join("");
      }
      if (schema === state.schema) state.tables = tables;
      return tables;
    } catch (e) { fail(e); }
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

  // ---- Data browser ----
  async function loadBrowserSchemas() {
    const c = currentConn();
    if (!c || c.type === "redis") return;
    try {
      state.schemas = await request(`/connections/${encodeURIComponent(c.id)}/schemas`);
      $("brSchema").innerHTML = state.schemas.map(s => `<option value="${esc(s.name)}">${esc(s.name)}</option>`).join("");
      state.schema = state.schemas[0]?.name || "";
      await loadBrowserTables();
    } catch (e) { fail(e); }
  }

  async function loadBrowserTables() {
    const c = currentConn();
    if (!c || c.type === "redis") return;
    const schema = $("brSchema").value || state.schema;
    try {
      state.tables = await request(`/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables`);
      $("brTable").innerHTML = state.tables.map(t => `<option value="${esc(t.name)}">${esc(t.name)}</option>`).join("");
    } catch (e) { fail(e); }
  }

  async function loadRows() {
    const c = currentConn();
    const table = $("brTable").value;
    if (!c || c.type === "redis" || !table) { toast("请选择 SQL 连接与表", "error"); return; }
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

  // ---- Redis ----
  async function scanRedis(nextCursor) {
    const c = currentConn();
    if (!c || c.type !== "redis") { toast("请先选择一个 Redis 连接", "error"); return; }
    const cursor = nextCursor || 0;
    try {
      const d = await request(`/redis/${encodeURIComponent(c.id)}/keys?cursor=${cursor}&match=${encodeURIComponent($("rdMatch").value || "*")}&count=${$("rdCount").value || 100}`);
      state.rdCursor = d.cursor;
      state.rdKeys = d.keys || [];
      $("rdCursor").textContent = "cursor " + d.cursor;
      $("rdKeyCount").textContent = state.rdKeys.length + " keys";
      $("rdKeyList").innerHTML = state.rdKeys.map(k =>
        `<button class="key-item ${state.rdSelected === k.key ? "selected" : ""}" data-key="${esc(k.key)}">
           <span class="k">${esc(k.key)}</span><span class="m">${esc(k.type)} · TTL ${k.ttl}</span>
         </button>`).join("") || '<div class="muted" style="padding:10px">无匹配 Key</div>';
    } catch (e) { fail(e); }
  }

  async function showRedisKey(key) {
    const c = currentConn();
    if (!c || c.type !== "redis") return;
    state.rdSelected = key;
    try {
      const v = await request(`/redis/${encodeURIComponent(c.id)}/key?key=${encodeURIComponent(key)}`);
      $("rdValMeta").textContent = `${v.type} · TTL ${v.ttl} · ${v.items ? v.items.length + " 项" : ""}`;
      let body = "";
      if (v.value !== undefined) body = "<pre>" + esc(v.value) + "</pre>";
      if (v.items && v.items.length) body = "<pre>" + esc(v.items.join("\n")) + "</pre>" +
        `<div class="muted">显示 ${v.items.length} / ${v.total || v.items.length} 项</div>`;
      body += `<div style="margin-top:12px;display:flex;gap:8px;align-items:center;flex-wrap:wrap">
        <input id="rdTTLInput" type="number" value="${v.ttl > 0 ? v.ttl : 60}" style="width:100px" placeholder="秒">
        <button id="btnSetTTL">设置 TTL</button>
        <button id="btnClearTTL">清除 TTL</button>
        <button class="danger" id="btnDelKey">删除 Key</button>
      </div>`;
      $("rdValue").className = "value-box";
      $("rdValue").innerHTML = body;
      $("btnSetTTL").onclick = () => setTTL(key, Number($("rdTTLInput").value));
      $("btnClearTTL").onclick = () => setTTL(key, -1);
      $("btnDelKey").onclick = () => deleteKeys([key]);
      scanRedis(0);
    } catch (e) { fail(e); }
  }

  async function setTTL(key, ttl) {
    const c = currentConn();
    try {
      const d = await request(`/redis/${encodeURIComponent(c.id)}/ttl`, { method: "POST", body: { key, ttl } });
      toast("TTL = " + d.ttl, "ok");
      await showRedisKey(key);
    } catch (e) { fail(e); }
  }

  async function deleteKeys(keys) {
    const c = currentConn();
    if (!(await confirmBox("确认删除 " + keys.length + " 个 Key？\n" + keys.join("\n"), "删除确认"))) return;
    try {
      const q = keys.map(k => "key=" + encodeURIComponent(k)).join("&");
      const d = await request(`/redis/${encodeURIComponent(c.id)}/keys?force=true&${q}`, { method: "DELETE" });
      toast("已删除 " + d.deleted + " 个 Key", "ok");
      state.rdSelected = "";
      $("rdValue").className = "value-box empty";
      $("rdValue").textContent = "点击左侧 Key 查看";
      scanRedis(0);
    } catch (e) { fail(e); }
  }

  function switchTab(tab) {
    document.querySelectorAll("#tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === tab));
    document.querySelectorAll(".page").forEach(p => p.classList.toggle("active", p.id === "page-" + tab));
  }

  // ---- Wiring ----
  $("tabs").addEventListener("click", e => {
    const b = e.target.closest("button[data-tab]");
    if (b) switchTab(b.dataset.tab);
  });
  $("connSelect").addEventListener("change", e => { if (e.target.value) selectConnection(e.target.value); });
  $("btnAddConn").addEventListener("click", () => openConnModal(null));
  $("btnCancelConn").addEventListener("click", () => { $("connModal").style.display = "none"; });
  $("fType").addEventListener("change", e => toggleFormFields(e.target.value));
  $("connForm").addEventListener("submit", e => {
    e.preventDefault();
    const type = $("fType").value;
    const payload = {
      name: $("fName").value.trim(), type,
      host: $("fHost").value.trim(), port: Number($("fPort").value) || 0,
      user: $("fUser").value.trim(), password: $("fPassword").value,
      database: $("fDatabase").value.trim(), file_path: $("fFilePath").value.trim(),
      ssl_mode: $("fSSLMode").value.trim(), redis_db: Number($("fRedisDB").value) || 0,
      tls: $("fTLS").checked
    };
    saveConnection(payload);
  });

  $("connList").addEventListener("click", async e => {
    const b = e.target.closest("button[data-act]");
    if (!b) return;
    const id = b.dataset.id, act = b.dataset.act;
    const c = state.conns.find(x => x.id === id);
    if (act === "use") selectConnection(id);
    else if (act === "edit") openConnModal(c);
    else if (act === "test") {
      try { await request(`/connections/${encodeURIComponent(id)}/test`, { method: "POST" }); toast("连接成功", "ok"); }
      catch (err) { fail(err); }
    } else if (act === "del") {
      if (!(await confirmBox("确认删除连接「" + c.name + "」？", "删除确认"))) return;
      try {
        await request(`/connections/${encodeURIComponent(id)}`, { method: "DELETE" });
        if (state.current === id) state.current = "";
        toast("已删除", "ok");
        await loadConnections();
      } catch (err) { fail(err); }
    }
  });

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

  $("brSchema").addEventListener("change", loadBrowserTables);
  $("btnLoadRows").addEventListener("click", () => { state.brOffset = 0; loadRows(); });
  $("btnLoadSchema").addEventListener("click", loadSchemaInfo);
  $("btnPrevPage").addEventListener("click", () => { state.brOffset = Math.max(0, state.brOffset - state.brLimit); loadRows(); });
  $("btnNextPage").addEventListener("click", () => { state.brOffset += state.brLimit; loadRows(); });

  $("btnScan").addEventListener("click", () => scanRedis(0));
  $("btnNextCursor").addEventListener("click", () => scanRedis(state.rdCursor));
  $("rdKeyList").addEventListener("click", e => {
    const b = e.target.closest("button[data-key]");
    if (b) showRedisKey(b.dataset.key);
  });
  $("btnRedisInfo").addEventListener("click", async () => {
    const c = currentConn();
    if (!c || c.type !== "redis") return;
    try {
      const d = await request(`/redis/${encodeURIComponent(c.id)}/info`);
      $("rdInfo").textContent = `db_size: ${d.db_size || "?"}\nredis_version: ${d.redis_version || "?"}\n\n` + (d.raw || "");
      $("rdInfoCard").style.display = "block";
    } catch (e) { fail(e); }
  });
  $("btnFlushDB").addEventListener("click", async () => {
    const c = currentConn();
    if (!c || c.type !== "redis") return;
    if (!(await confirmBox("确认清空当前 Redis DB？此操作不可撤销！", "危险操作确认"))) return;
    try {
      await request(`/redis/${encodeURIComponent(c.id)}/flush`, { method: "POST", body: { all: false, force: true } });
      toast("已清空当前 DB", "ok");
      scanRedis(0);
    } catch (e) { fail(e); }
  });

  loadConnections();
})();
