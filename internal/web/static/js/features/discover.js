// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail } = D;
  let dbs = [];

  function sizeText(n) {
    if (!n) return "0 B";
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    return (n / 1024 / 1024).toFixed(2) + " MB";
  }

  async function runDiscover() {
    const inspect = $("dkInspect").checked;
    try {
      const res = await request("/discover?inspect=" + (inspect ? "true" : "false"));
      dbs = res.databases || [];
      $("dkMeta").textContent = `软件 ${res.software.length} · 数据库 ${dbs.length}` +
        (res.warnings && res.warnings.length ? ` · 警告 ${res.warnings.length}` : "");
      $("dkSwMeta").textContent = res.software.length ? "检测完成" : "未检测到数据库软件";
      $("dkSoftware").innerHTML = (res.software || []).map(s =>
        `<div style="margin-bottom:8px;padding-bottom:6px;border-bottom:1px solid var(--border)">
          <strong>${esc(s.name)}</strong> ${s.version ? `<span class="muted">${esc(s.version)}</span>` : ""}
          ${s.binary ? `<div class="muted">程序: ${esc(s.binary)}</div>` : ""}
          ${s.data_dir ? `<div class="muted">数据目录: ${esc(s.data_dir)}</div>` : ""}
          ${s.config_path ? `<div class="muted">配置: ${esc(s.config_path)}</div>` : ""}
        </div>`).join("") || '<div class="muted">无</div>';
      $("dkDatabases").innerHTML = dbs.map((db, i) =>
        `<button class="key-item" data-db="${i}">
          <span class="k">${esc(db.name)} <span class="tag ${esc(db.type)}">${esc(db.type)}</span></span>
          <span class="m">${esc(db.path || (db.host + ":" + db.port))} · ${esc(db.source || "")} · ${sizeText(db.size)}</span>
        </button>`).join("") || '<div class="muted" style="padding:10px">未发现数据库</div>';
      if (inspect && res.contents && res.contents.length) {
        renderContents(res.contents);
        toast("自动探测与内容查找完成", "ok");
      } else {
        $("dkContent").className = "table-wrap empty";
        $("dkContent").textContent = "点击左侧数据库自动执行内容查找";
        toast("自动探测完成", "ok");
      }
    } catch (e) { fail(e); }
  }

  async function lookupOne(db) {
    const q = new URLSearchParams({ type: db.type, name: db.name });
    if (db.path) q.set("path", db.path);
    if (db.host) q.set("host", db.host);
    if (db.port) q.set("port", String(db.port));
    try {
      const contents = await request("/discover/inspect?" + q.toString());
      renderContents(contents);
      toast("已自动执行查找", "ok");
    } catch (e) { fail(e); }
  }

  function renderContents(contents) {
    const box = $("dkContent");
    box.className = "table-wrap";
    const totalTables = contents.reduce((n, c) => n + (c.tables ? c.tables.length : 0), 0);
    $("dkContentMeta").textContent = `${contents.length} 个库 · ${totalTables} 张表`;
    let html = "";
    for (const c of contents) {
      html += `<h4 style="margin:12px 0 6px">${esc(c.database)} <span class="muted">(${esc(c.type)})</span></h4>`;
      if (c.error) {
        html += `<div class="${c.credentials_needed ? "muted" : "toast error"}" style="position:static;display:inline-block">${esc(c.error)}</div>`;
      }
      for (const t of c.tables || []) {
        html += `<div class="muted" style="margin:6px 0">${esc(t.name)} · ${t.count ?? (t.rows || []).length} 行</div>`;
        html += "<table><thead><tr>" + (t.columns || []).map(x => `<th>${esc(x)}</th>`).join("") + "</tr></thead><tbody>";
        for (const row of t.rows || []) {
          html += "<tr>" + (t.columns || []).map((_, i) => `<td>${esc(row[i])}</td>`).join("") + "</tr>";
        }
        html += "</tbody></table>";
      }
      if (!c.tables || !c.tables.length) html += '<div class="muted">无表或目录不可读</div>';
    }
    box.innerHTML = html || '<div class="empty">无内容</div>';
  }

  function init() {
    $("btnDiscover").addEventListener("click", runDiscover);
    $("dkDatabases").addEventListener("click", e => {
      const b = e.target.closest("button[data-db]");
      if (b && dbs[Number(b.dataset.db)]) lookupOne(dbs[Number(b.dataset.db)]);
    });
  }

  D.initDiscover = init;
})(window.DBM);
