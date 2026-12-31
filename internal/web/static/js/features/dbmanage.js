// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, state, toast, request, fail } = D;

  const TYPE_INFO = {
    sqlite: { label: "SQLite", desc: "本地文件数据库，可新建 .db 文件" },
    mysql: { label: "MySQL / MariaDB", desc: "创建数据库，可选创建用户并授权" },
    postgres: { label: "PostgreSQL", desc: "创建数据库，可选创建登录角色" },
    redis: { label: "Redis", desc: "选择逻辑 DB，可写入初始键值" }
  };

  let catalog = null;
  let kind = "";
  let showCreate = false;
  let busy = false;

  function setStep(n) {
    document.querySelectorAll("#dbSteps .step").forEach(el => {
      const s = Number(el.dataset.step);
      el.classList.toggle("active", s === n);
      el.classList.toggle("done", s < n);
    });
  }

  function currentKind() {
    return catalog && catalog.kinds.find(k => k.type === kind);
  }

  function renderKinds() {
    const box = $("dmStep1");
    if (!catalog) {
      box.innerHTML = '<div class="card" style="padding:20px;color:var(--muted)">正在探测数据库…</div>';
      return;
    }
    box.innerHTML = catalog.kinds.map(k => {
      const saved = k.databases.filter(d => d.saved).length;
      const disc = k.databases.length - saved;
      const info = TYPE_INFO[k.type] || { label: k.label, desc: "" };
      return `<button type="button" class="card dm-kind" data-kind="${esc(k.type)}">
        <div class="dm-kind-title">${esc(info.label)} <span class="tag ${esc(k.type)}">${esc(k.type)}</span></div>
        <div class="dm-kind-desc">${esc(info.desc)}</div>
        <div class="dm-kind-meta">数据库 ${k.databases.length} 个（已保存 ${saved} · 自动发现 ${disc}）</div>
        <div class="dm-kind-go">选择 →</div>
      </button>`;
    }).join("");
  }

  function chooseKind(t) {
    kind = t;
    showCreate = false;
    setStep(2);
    $("dmStep1").style.display = "none";
    $("dmStep2").style.display = "";
    renderStep2();
  }

  function backToKinds() {
    kind = "";
    showCreate = false;
    setStep(1);
    $("dmStep2").style.display = "none";
    $("dmStep1").style.display = "";
    renderStep2();
  }

  function serverOptions(k) {
    const opts = ['<option value="">-- 手动填写服务器 --</option>'];
    (k.servers || []).forEach((s, i) => {
      if (s.connection_id) {
        opts.push(`<option value="conn:${esc(s.connection_id)}">${esc(s.name || s.host)}（${esc(s.user || "")}@${esc(s.host)}:${s.port}）已保存凭据</option>`);
      } else {
        opts.push(`<option value="disc:${i}">${esc(s.host)}:${s.port} · 自动发现（需填写凭据）</option>`);
      }
    });
    return opts.join("");
  }

  function createFormHTML(k) {
    const t = k.type;
    let fields = '<div class="form-grid">';
    if (t === "sqlite") {
      fields += `<label>数据库名 <input id="dmName" placeholder="例如 myapp" required></label>
        <label>文件路径（可选） <input id="dmFilePath" placeholder="留空保存到 数据目录/databases/&lt;名称&gt;.db"></label>`;
    } else {
      const nameLabel = t === "redis" ? "连接名称" : "数据库名";
      const namePh = t === "redis" ? "例如 cache" : "例如 myapp";
      fields += `<label>${nameLabel} <input id="dmName" placeholder="${namePh}" required></label>
        <label>目标服务器 <select id="dmServer">${serverOptions(k)}</select></label>`;
      if (t === "mysql" || t === "postgres") {
        fields += `<label>主机 <input id="dmHost" placeholder="127.0.0.1"></label>
          <label>端口 <input id="dmPort" type="number" placeholder="${t === "mysql" ? 3306 : 5432}"></label>
          <label>管理员用户 <input id="dmUser" placeholder="${t === "mysql" ? "root" : "postgres"}"></label>
          <label>管理员密码 <input id="dmPassword" type="password" autocomplete="new-password" placeholder="选择已保存连接时留空"></label>`;
      } else if (t === "redis") {
        fields += `<label>主机 <input id="dmHost" placeholder="127.0.0.1"></label>
          <label>端口 <input id="dmPort" type="number" placeholder="6379"></label>
          <label>Redis 密码 <input id="dmPassword" type="password" autocomplete="new-password" placeholder="无密码留空"></label>
          <label>DB 号 <input id="dmRedisDB" type="number" min="0" value="0"></label>`;
      }
    }
    fields += "</div>";

    if (t === "mysql" || t === "postgres") {
      fields += `<div class="dm-section">
        <label class="inline"><input type="checkbox" id="dmCreateUser"> 同时创建用户并授权</label>
        <div id="dmUserFields" class="form-grid" style="display:none;margin-top:10px">
          <label>新用户名 <input id="dmNewUser" placeholder="app_user"></label>
          <label>新用户密码 <input id="dmNewPassword" type="password" autocomplete="new-password"></label>
        </div>
      </div>`;
    }
    if (t === "redis") {
      fields += `<div class="dm-section"><strong style="font-size:13px">初始键值（可选）</strong>
        <div class="form-grid" style="margin-top:8px">
          <label>Key <input id="dmKey" placeholder="例如 init:flag"></label>
          <label>值 <input id="dmValue" placeholder="例如 ready"></label>
          <label>TTL（秒，0=永久） <input id="dmTTL" type="number" min="0" value="0"></label>
        </div>
      </div>`;
    }
    if (t === "sqlite") {
      fields += '<div class="muted" style="margin-top:10px">将在本机创建新的 SQLite 数据库文件，不会覆盖已有文件。</div>';
    }
    return `<div class="card" id="dmCreateCard" style="margin-bottom:12px">
      <div class="result-head"><strong>创建 ${esc(k.label)} 数据库</strong><span class="muted">创建后自动保存为连接并打开管理</span></div>
      <form id="dmCreateForm" class="dm-form" style="padding:14px">
        ${fields}
        <div class="modal-actions">
          <button type="button" id="btnDmCancelCreate">取消</button>
          <button type="submit" class="primary" ${busy ? "disabled" : ""}>创建数据库</button>
        </div>
      </form>
    </div>`;
  }

  function renderStep2() {
    const k = currentKind();
    const box = $("dmStep2");
    if (!k) { box.innerHTML = ""; return; }
    const rows = k.databases.map((d, i) => {
      const detail = d.path || ((d.host || "") + (d.port ? ":" + d.port : ""));
      return `<tr>
        <td><strong>${esc(d.name)}</strong></td>
        <td>${d.saved ? '<span class="tag">已保存连接</span>' : '<span class="tag discover">自动发现</span>'}</td>
        <td class="muted">${esc(detail)}</td>
        <td><button class="mini primary" data-open="${i}">管理 &amp; 修改</button></td>
      </tr>`;
    }).join("");
    let html = `<div class="card" style="margin-bottom:12px">
      <div class="result-head">
        <strong>${esc(k.label)} · 选择数据库</strong>
        <span style="display:flex;gap:8px;align-items:center">
          <button class="mini" id="btnDmBack">← 重新选择种类</button>
          ${k.type !== "sqlite" ? '<button class="mini" id="btnDmPwd">修改密码</button>' : ""}
          <button class="primary mini" id="btnDmToggleCreate">${showCreate ? "收起创建表单" : "+ 创建数据库"}</button>
        </span>
      </div>
      <div class="table-wrap">${k.databases.length
        ? `<table><thead><tr><th>数据库</th><th>来源</th><th>位置</th><th>操作</th></tr></thead><tbody>${rows}</tbody></table>`
        : '<div style="padding:24px;color:var(--muted)">该种类下暂无数据库，点击「+ 创建数据库」新建</div>'}</div>
    </div>`;
    if (showCreate) html += createFormHTML(k);
    box.innerHTML = html;
    bindStep2(k);
  }

  function bindStep2(k) {
    const back = $("btnDmBack");
    if (back) back.addEventListener("click", backToKinds);
    const pwd = $("btnDmPwd");
    if (pwd) {
      pwd.addEventListener("click", () => {
        const srv = (k.servers || []).find(x => x.connection_id) || (k.servers || [])[0] || {};
        if (D.openPasswordModal) {
          D.openPasswordModal({
            type: k.type, connectionId: srv.connection_id || "", connectionName: srv.name || k.label,
            host: srv.host || "", port: srv.port || 0, user: srv.user || ""
          });
        }
      });
    }
    const toggle = $("btnDmToggleCreate");
    if (toggle) toggle.addEventListener("click", () => { showCreate = !showCreate; renderStep2(); });
    $("dmStep2").querySelectorAll("[data-open]").forEach(btn => {
      btn.addEventListener("click", () => openDb(k, k.databases[Number(btn.dataset.open)]));
    });
    const form = $("dmCreateForm");
    if (!form) return;
    const cancel = $("btnDmCancelCreate");
    if (cancel) cancel.addEventListener("click", () => { showCreate = false; renderStep2(); });
    const serverSel = $("dmServer");
    if (serverSel) {
      serverSel.addEventListener("change", () => {
        const val = serverSel.value;
        const hostEl = $("dmHost"), portEl = $("dmPort");
        if (val.startsWith("conn:")) {
          const id = val.slice(5);
          const s = (k.servers || []).find(x => x.connection_id === id);
          if (s && hostEl) hostEl.value = s.host || "";
          if (s && portEl) portEl.value = s.port || "";
        } else if (val.startsWith("disc:")) {
          const s = (k.servers || [])[Number(val.slice(5))];
          if (s && hostEl) hostEl.value = s.host || "";
          if (s && portEl) portEl.value = s.port || "";
        }
      });
    }
    const chk = $("dmCreateUser");
    if (chk) {
      chk.addEventListener("change", () => {
        $("dmUserFields").style.display = chk.checked ? "" : "none";
      });
    }
    form.addEventListener("submit", submitCreate);
  }

  function buildPayload(k) {
    const t = k.type;
    const payload = { type: t, name: $("dmName").value.trim() };
    if (t === "sqlite") {
      const fp = $("dmFilePath").value.trim();
      if (fp) payload.file_path = fp;
      return payload;
    }
    const sel = $("dmServer") ? $("dmServer").value : "";
    if (sel.startsWith("conn:")) payload.connection_id = sel.slice(5);
    if (sel.startsWith("disc:")) {
      const s = (k.servers || [])[Number(sel.slice(5))];
      if (s) { payload.host = s.host; payload.port = s.port; }
    }
    const hostEl = $("dmHost"), portEl = $("dmPort");
    if (!payload.connection_id) {
      if (!payload.host && hostEl && hostEl.value.trim()) payload.host = hostEl.value.trim();
      if (!payload.port && portEl && portEl.value) payload.port = Number(portEl.value) || 0;
      if ($("dmUser")) payload.user = $("dmUser").value.trim();
      if ($("dmPassword")) payload.password = $("dmPassword").value;
    }
    if (t === "redis") {
      payload.redis_db = Number($("dmRedisDB").value) || 0;
      const key = $("dmKey").value.trim();
      if (key) {
        payload.key = key;
        payload.value = $("dmValue").value;
        payload.ttl = Number($("dmTTL").value) || 0;
      }
    } else if ($("dmCreateUser") && $("dmCreateUser").checked) {
      payload.create_user = true;
      payload.new_user = $("dmNewUser").value.trim();
      payload.new_password = $("dmNewPassword").value;
    }
    return payload;
  }

  async function submitCreate(e) {
    e.preventDefault();
    const k = currentKind();
    if (!k || busy) return;
    const payload = buildPayload(k);
    busy = true;
    try {
      const res = await request("/dbmanage/create", { method: "POST", body: payload });
      busy = false;
      toast(res.message || ("已创建数据库 " + res.connection.name), "ok");
      showCreate = false;
      await D.loadConnections();
      await loadCatalog();
      renderStep2();
      openConnection(res.connection.id, payload.name);
    } catch (err) {
      busy = false;
      fail(err);
      const btn = document.querySelector('#dmCreateForm button[type="submit"]');
      if (btn) btn.disabled = false;
    }
  }

  async function openDb(k, d) {
    try {
      let conn = null;
      if (d.connection_id) {
        conn = state.conns.find(c => c.id === d.connection_id);
      }
      if (!conn) {
        conn = await request("/dbmanage/open", {
          method: "POST",
          body: {
            type: d.type || k.type, name: d.name,
            path: d.path || "", host: d.host || "", port: d.port || 0
          }
        });
        await D.loadConnections();
      }
      if (!conn) throw new Error("无法解析该数据库连接");
      openConnection(conn.id, d.name);
    } catch (e) { fail(e); }
  }

  function openConnection(id, name) {
    setStep(3);
    D.selectConnection(id);
    toast("已打开数据库" + (name ? "：" + name : ""), "ok");
  }

  async function loadCatalog() {
    try {
      catalog = await request("/dbmanage/catalog");
      renderKinds();
      if (kind) renderStep2();
    } catch (e) {
      $("dmStep1").innerHTML = '<div class="card" style="padding:20px">加载失败：' + esc(e.message) + "</div>";
      fail(e);
    }
  }

  function init() {
    $("dmStep1").addEventListener("click", e => {
      const b = e.target.closest("[data-kind]");
      if (b) chooseKind(b.dataset.kind);
    });
    $("btnDmRefresh").addEventListener("click", async () => {
      catalog = null;
      $("dmStep1").innerHTML = '<div class="card" style="padding:20px;color:var(--muted)">正在探测数据库…</div>';
      await D.loadConnections();
      await loadCatalog();
    });
    D.loadDbManage = loadCatalog;
    loadCatalog();
  }

  D.initDbManage = init;
})(window.DBM);
