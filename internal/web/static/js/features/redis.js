// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, state, toast, request, fail, confirmBox, currentConn } = D;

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
      body += `<div class="edit-actions" style="margin-top:12px;display:flex;gap:8px;align-items:center;flex-wrap:wrap">
        <input id="rdTTLInput" type="number" value="${v.ttl > 0 ? v.ttl : 60}" style="width:100px" placeholder="秒">
        <button id="btnSetTTL">设置 TTL</button>
        <button id="btnClearTTL">清除 TTL</button>
        <button id="btnEditValue">编辑值</button>
        <button class="danger" id="btnDelKey">删除 Key</button>
      </div><div id="rdEditArea"></div>`;
      $("rdValue").className = "value-box";
      $("rdValue").innerHTML = body;
      $("btnSetTTL").onclick = () => setTTL(key, Number($("rdTTLInput").value));
      $("btnClearTTL").onclick = () => setTTL(key, -1);
      $("btnDelKey").onclick = () => deleteKeys([key]);
      if (D.onRedisValueLoaded) D.onRedisValueLoaded(v);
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

  function init() {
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
    $("btnFlushAll").addEventListener("click", async () => {
      const c = currentConn();
      if (!c || c.type !== "redis") return;
      if (!(await confirmBox("确认清空所有 Redis DB？此操作不可撤销！", "危险操作确认"))) return;
      try {
        await request(`/redis/${encodeURIComponent(c.id)}/flush`, { method: "POST", body: { all: true, force: true } });
        toast("已清空所有 DB", "ok");
        scanRedis(0);
      } catch (e) { fail(e); }
    });
  }

  D.scanRedis = scanRedis;
  D.showRedisKey = showRedisKey;
  D.deleteKeys = deleteKeys;
  D.initRedis = init;
})(window.DBM);
