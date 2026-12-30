// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail, state } = D;
  let last = null;

  function sizeText(n) {
    if (!n) return "0 B";
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    return (n / 1024 / 1024).toFixed(2) + " MB";
  }

  function refreshRemoteConns() {
    const sel = $("rmConn");
    const current = sel.value;
    const ssh = state.conns.filter(c => c.type === "ssh");
    sel.innerHTML = '<option value="">-- 选择 SSH 主机 --</option>' +
      ssh.map(c => `<option value="${esc(c.id)}">${esc(c.name)} (${esc(c.host)}:${c.port || 22})</option>`).join("");
    sel.value = ssh.some(c => c.id === current) ? current : "";
  }

  function selectRemoteConn(id) {
    $("rmConn").value = id;
    $("rmHost").textContent = "";
    $("rmSoftware").innerHTML = '<div class="muted" style="padding:10px">点击「自动扫描」</div>';
    $("rmServices").innerHTML = '<div class="empty">等待扫描</div>';
    $("rmFiles").innerHTML = '<div class="empty">等待扫描</div>';
  }

  async function scan() {
    const id = $("rmConn").value;
    if (!id) { toast("请先选择 SSH 主机连接", "error"); return; }
    const q = new URLSearchParams({
      depth: String(Number($("rmDepth").value) || 4),
      max: String(Number($("rmMax").value) || 100)
    });
    const roots = $("rmRoots").value.trim();
    if (roots) q.set("roots", roots);
    try {
      const res = await request(`/remote/${encodeURIComponent(id)}/scan?${q}`);
      last = { id, res };
      $("rmHost").textContent = `${res.host.user}@${res.host.hostname} · ${res.host.os}`;
      renderSoftware(res);
      renderServices(res);
      renderFiles(res);
      toast("远程扫描完成", "ok");
    } catch (e) { fail(e); }
  }

  function renderSoftware(res) {
    const list = res.software || [];
    let html = '<div style="font-weight:600;margin-bottom:8px">主机信息</div>' +
      `<div class="muted">${esc(res.host.user)}@${esc(res.host.hostname)}<br>${esc(res.host.os)}</div>` +
      '<div style="font-weight:600;margin:12px 0 6px">数据库软件 / 服务</div>';
    if (!list.length) html += '<div class="muted">未检测到数据库软件</div>';
    for (const s of list) {
      html += `<div style="margin-bottom:8px;padding-bottom:6px;border-bottom:1px solid var(--border)">
        <strong>${esc(s.name)}</strong> ${s.running ? '<span class="tag sqlite">运行中</span>' : '<span class="muted">未运行</span>'}
        ${s.binary ? `<div class="muted">命令: ${esc(s.binary)}</div>` : ""}
        ${s.service ? `<div class="muted">服务: ${esc(s.service)}</div>` : ""}
        ${s.exec_start ? `<div class="muted">路径: ${esc(s.exec_start)}</div>` : ""}
      </div>`;
    }
    $("rmSoftware").innerHTML = html;
  }

  function renderServices(res) {
    const svcs = res.services || [];
    const cfgs = res.config_files || [];
    $("rmSvcMeta").textContent = `${svcs.length} 个监听端口 · ${cfgs.length} 个配置文件`;
    let html = "";
    if (svcs.length) {
      html += "<table><thead><tr><th>服务</th><th>监听地址</th><th>端口</th><th>隧道</th><th>操作</th></tr></thead><tbody>" +
        svcs.map(s => `<tr><td>${esc(s.name)}</td><td>${esc(s.bind)}</td><td>${s.port}</td>
          <td>${s.tunnel_required ? "需 SSH 隧道" : "可直连"}</td>
          <td><button class="mini" data-tunnel="${s.port}">建隧道并连接</button></td></tr>`).join("") + "</tbody></table>";
    } else {
      html += '<div class="empty">未发现监听中的数据库端口</div>';
    }
    if (cfgs.length) {
      html += '<h4 style="margin:12px 0 4px">配置文件</h4><div class="muted" style="font-family:Consolas,monospace">' +
        cfgs.map(c => esc(c)).join("<br>") + "</div>";
    }
    $("rmServices").innerHTML = html;
    $("rmServices").className = "table-wrap";
  }

  function renderFiles(res) {
    const files = res.files || [];
    $("rmFileMeta").textContent = `${files.length} 个文件`;
    if (!files.length) {
      $("rmFiles").innerHTML = '<div class="empty">未发现 SQLite/数据库文件</div>';
      return;
    }
    $("rmFiles").innerHTML = "<table><thead><tr><th>路径</th><th>大小</th><th>修改时间</th><th>操作</th></tr></thead><tbody>" +
      files.map((f, i) => `<tr><td>${esc(f.path)}</td><td>${sizeText(f.size)}</td><td>${esc(f.modified)}</td>
        <td><button class="mini" data-fetch="${i}">拉取并连接</button></td></tr>`).join("") + "</tbody></table>";
    $("rmFiles").className = "table-wrap";
  }

  async function startTunnel(port) {
    if (!last) return;
    try {
      const res = await request(`/remote/${encodeURIComponent(last.id)}/tunnel`, {
        method: "POST", body: { target_port: port }
      });
      toast(`隧道已建立：127.0.0.1:${res.tunnel.local_port}`, "ok");
      await D.loadConnections();
      if (res.connection) D.selectConnection(res.connection.id);
      await loadTunnels();
    } catch (e) { fail(e); }
  }

  async function fetchFile(path) {
    if (!last) return;
    try {
      const res = await request(`/remote/${encodeURIComponent(last.id)}/fetch`, {
        method: "POST", body: { remote_path: path }
      });
      toast(`已拉取 ${sizeText(res.size)} 并建立连接`, "ok");
      await D.loadConnections();
      D.selectConnection(res.connection.id);
    } catch (e) { fail(e); }
  }

  async function loadTunnels() {
    const id = $("rmConn").value;
    if (!id) return;
    try {
      const list = await request(`/remote/${encodeURIComponent(id)}/tunnels`);
      $("rmTunnelCard").style.display = "block";
      $("rmTunnels").innerHTML = list.length
        ? "<table><thead><tr><th>本地端口</th><th>远程目标</th><th>创建时间</th><th>操作</th></tr></thead><tbody>" +
          list.map(t => `<tr><td>127.0.0.1:${t.local_port}</td><td>${esc(t.target_host)}:${t.target_port}</td>
            <td>${esc(t.created_at)}</td><td><button class="mini" data-close-tunnel="${t.local_port}">关闭</button></td></tr>`).join("") + "</tbody></table>"
        : '<div class="empty">无活动隧道</div>';
    } catch (e) { fail(e); }
  }

  function init() {
    const origLoad = D.loadConnections;
    D.loadConnections = async function () {
      await origLoad();
      refreshRemoteConns();
    };
    $("rmConn").addEventListener("change", e => selectRemoteConn(e.target.value));
    $("btnRemoteScan").addEventListener("click", scan);
    $("btnRemoteTunnels").addEventListener("click", loadTunnels);
    $("rmServices").addEventListener("click", e => {
      const b = e.target.closest("button[data-tunnel]");
      if (b) startTunnel(Number(b.dataset.tunnel));
    });
    $("rmFiles").addEventListener("click", e => {
      const b = e.target.closest("button[data-fetch]");
      if (b && last) fetchFile(last.res.files[Number(b.dataset.fetch)].path);
    });
    $("rmTunnels").addEventListener("click", async e => {
      const b = e.target.closest("button[data-close-tunnel]");
      if (!b || !last) return;
      try {
        await request(`/remote/${encodeURIComponent(last.id)}/tunnels/${b.dataset.closeTunnel}`, { method: "DELETE" });
        toast("隧道已关闭", "ok");
        loadTunnels();
      } catch (err) { fail(err); }
    });
    refreshRemoteConns();
  }

  D.initRemote = init;
  D.selectRemoteConn = selectRemoteConn;
})(window.DBM);
