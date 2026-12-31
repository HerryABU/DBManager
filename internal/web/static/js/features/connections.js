// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, state, toast, request, fail, confirmBox, refreshConnSelect, currentConn } = D;

  async function loadConnections() {
    try {
      state.conns = await request("/connections");
      refreshConnSelect();
      renderConnCards();
    } catch (e) { fail(e); }
  }

  function renderConnCards() {
    const box = $("connList");
    if (!state.conns.length) {
      box.innerHTML = '<div class="card" style="padding:24px;color:var(--muted)">暂无连接，点击「新建连接」或到「目录扫描」导入</div>';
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
          ${c.type !== "sqlite" && c.type !== "ssh" ? `<button class="mini" data-act="pwd" data-id="${esc(c.id)}">改密</button>` : ""}
          <button class="mini" data-act="del" data-id="${esc(c.id)}">删除</button>
        </div></div>`;
    }).join("");
  }

  function toggleFormFields(type) {
    const sql = type === "mysql" || type === "postgres";
    const hostBased = sql || type === "redis" || type === "ssh";
    document.querySelectorAll("#connForm .sql-only").forEach(el => el.style.display = sql ? "" : "none");
    document.querySelectorAll("#connForm .sqlite-only").forEach(el => el.style.display = type === "sqlite" ? "" : "none");
    document.querySelectorAll("#connForm .cred-only").forEach(el => el.style.display = hostBased ? "" : "none");
    document.querySelectorAll("#connForm .redis-only").forEach(el => el.style.display = type === "redis" ? "" : "none");
  }

  function openModal(c) {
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
      if (!state.current) {
        const found = state.conns.find(c => c.name === payload.name);
        if (found) selectConnection(found.id);
      }
    } catch (e) { fail(e); }
  }

  function selectConnection(id) {
    state.current = id;
    state.schema = "";
    state.schemas = [];
    state.tables = [];
    $("connSelect").value = id;
    D.updateConnBadge();
    const c = currentConn();
    if (D.onSelectConnection) D.onSelectConnection(c);
  }

  function init() {
    $("btnAddConn").addEventListener("click", () => openModal(null));
    $("btnCancelConn").addEventListener("click", () => { $("connModal").style.display = "none"; });
    $("fType").addEventListener("change", e => toggleFormFields(e.target.value));
    $("connForm").addEventListener("submit", e => {
      e.preventDefault();
      saveConnection({
        name: $("fName").value.trim(), type: $("fType").value,
        host: $("fHost").value.trim(), port: Number($("fPort").value) || 0,
        user: $("fUser").value.trim(), password: $("fPassword").value,
        database: $("fDatabase").value.trim(), file_path: $("fFilePath").value.trim(),
        ssl_mode: $("fSSLMode").value.trim(), redis_db: Number($("fRedisDB").value) || 0,
        tls: $("fTLS").checked
      });
    });
    $("connSelect").addEventListener("change", e => { if (e.target.value) selectConnection(e.target.value); });
    $("connList").addEventListener("click", async e => {
      const b = e.target.closest("button[data-act]");
      if (!b) return;
      const id = b.dataset.id, act = b.dataset.act;
      const c = state.conns.find(x => x.id === id);
      if (act === "use") selectConnection(id);
      else if (act === "edit") openModal(c);
      else if (act === "pwd") {
        if (D.openPasswordModal) {
          D.openPasswordModal({
            type: c.type, connectionId: c.id, connectionName: c.name,
            host: c.host || "", port: c.port || 0, user: c.user || ""
          });
        }
      } else if (act === "test") {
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
  }

  D.loadConnections = loadConnections;
  D.selectConnection = selectConnection;
  D.initConnections = init;
})(window.DBM);
