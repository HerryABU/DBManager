// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail } = D;
  let files = [];

  function sizeText(n) {
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    return (n / 1024 / 1024).toFixed(2) + " MB";
  }

  async function scan() {
    const dir = $("scDir").value.trim();
    const depth = Number($("scDepth").value) || 3;
    const max = Number($("scMax").value) || 300;
    const q = new URLSearchParams({ depth: String(depth), max: String(max) });
    if (dir) q.set("dir", dir);
    try {
      const res = await request("/scan?" + q.toString());
      files = res.files || [];
      $("scMeta").textContent = `${res.dirs_scanned} 个目录 · ${files.length} 个文件` + (res.truncated ? " (已截断)" : "");
      $("scStatus").textContent = res.root;
      $("scResult").className = "table-wrap";
      if (!files.length) {
        $("scResult").innerHTML = '<div class="empty">未发现 SQLite/数据库文件</div>';
        return;
      }
      let html = '<table><thead><tr><th></th><th>名称</th><th>路径</th><th>大小</th><th>修改时间</th><th>状态</th><th>操作</th></tr></thead><tbody>';
      files.forEach((f, i) => {
        html += `<tr>
          <td><input type="checkbox" class="sc-check" data-i="${i}" ${f.connected ? "" : "checked"}></td>
          <td>${esc(f.name)}</td><td>${esc(f.path)}</td><td>${sizeText(f.size)}</td>
          <td>${esc(f.mod_time ? f.mod_time.replace("T", " ").slice(0, 19) : "")}</td>
          <td>${f.connected ? '<span class="tag sqlite">已连接</span>' : "未连接"}</td>
          <td><button class="mini" data-import="${i}">${f.connected ? "打开" : "导入并打开"}</button></td>
        </tr>`;
      });
      $("scResult").innerHTML = html + "</tbody></table>";
    } catch (e) { fail(e); }
  }

  async function importPaths(paths, openFirst) {
    if (!paths.length) { toast("请先勾选文件", "error"); return; }
    try {
      const res = await request("/scan/import", { method: "POST", body: { paths } });
      const created = res.created || [];
      const skipped = res.skipped || [];
      await D.loadConnections();
      toast(`导入 ${created.length} 个连接` + (skipped.length ? `，跳过 ${skipped.length} 个` : ""), "ok");
      if (openFirst && created.length) D.selectConnection(created[0].id);
      else await scan();
    } catch (e) { fail(e); }
  }

  function init() {
    $("btnScanDir").addEventListener("click", scan);
    $("btnImportAll").addEventListener("click", () => {
      const checked = Array.from(document.querySelectorAll(".sc-check:checked")).map(el => files[Number(el.dataset.i)].path);
      importPaths(checked, false);
    });
    $("scResult").addEventListener("click", e => {
      const b = e.target.closest("button[data-import]");
      if (!b) return;
      const f = files[Number(b.dataset.import)];
      if (!f) return;
      if (f.connected) {
        D.selectConnection(f.conn_id);
      } else {
        importPaths([f.path], true);
      }
    });
  }

  D.initScan = init;
})(window.DBM);
