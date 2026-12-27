// SPDX-License-Identifier: AGPL-3.0-or-later
window.DBM = (function () {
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

  function switchTab(tab) {
    document.querySelectorAll("#tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === tab));
    document.querySelectorAll(".page").forEach(p => p.classList.toggle("active", p.id === "page-" + tab));
  }

  function updateConnBadge() {
    const c = currentConn();
    $("connType").textContent = c ? c.type : "";
  }

  function refreshConnSelect() {
    const sel = $("connSelect");
    sel.innerHTML = '<option value="">-- 未选择 --</option>' +
      state.conns.map(c => '<option value="' + esc(c.id) + '">' + esc(c.name) + ' (' + esc(c.type) + ')</option>').join("");
    if (!state.conns.some(c => c.id === state.current)) state.current = "";
    sel.value = state.current;
    updateConnBadge();
  }

  return {
    api, $, esc, state, toast, request, fail, confirmBox,
    renderTable, switchTab, updateConnBadge, refreshConnSelect, currentConn
  };
})();
