// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail, currentConn } = D;
  let current = null;

  async function postEdit(payload) {
    const c = currentConn();
    if (!c || c.type !== "redis") return;
    try {
      await request(`/redis/${encodeURIComponent(c.id)}/value`, { method: "POST", body: payload });
      toast("已保存", "ok");
      await D.showRedisKey(payload.key);
    } catch (e) { fail(e); }
  }

  function itemRows(v, labelFn, deletePayload) {
    if (!v.items || !v.items.length) return '<div class="muted">无条目</div>';
    return '<div style="display:flex;flex-direction:column;gap:4px;margin-top:8px">' +
      v.items.map((item, i) => `<div style="display:flex;gap:8px;align-items:center">
        <span style="flex:1;font-family:Consolas,monospace">${esc(item)}</span>
        <button class="mini" data-rv-del="${i}">${esc(labelFn(item, i))}</button>
      </div>`).join("") + "</div>";
  }

  function renderEditor(v) {
    current = v;
    const box = $("rdEditArea");
    const key = v.key;
    let html = '<h4 style="margin:10px 0 6px">在线编辑</h4>';
    if (v.type === "string") {
      html += `<textarea id="rvString" style="width:100%;height:110px;font-family:Consolas,monospace">${esc(v.value)}</textarea>
        <button class="primary" id="rvSaveString" style="margin-top:8px">保存值</button>`;
    } else if (v.type === "hash") {
      html += `<div style="display:flex;gap:8px;flex-wrap:wrap">
        <input id="rvHashField" placeholder="field" style="width:180px">
        <input id="rvHashValue" placeholder="value" style="width:240px">
        <button class="primary" id="rvHashSet">设置字段</button></div>` +
        itemRows(v, () => "删除字段", (item) => ({ type: "hash", key, field: item.split(" : ")[0], delete: true }));
    } else if (v.type === "list") {
      html += `<div style="display:flex;gap:8px;flex-wrap:wrap">
        <input id="rvListValue" placeholder="元素值" style="width:280px">
        <button class="primary" id="rvListPush">追加元素</button></div>` +
        itemRows(v, () => "删除", (item) => ({ type: "list", key, action: "remove", value: item }));
    } else if (v.type === "set") {
      html += `<div style="display:flex;gap:8px;flex-wrap:wrap">
        <input id="rvSetMember" placeholder="成员" style="width:280px">
        <button class="primary" id="rvSetAdd">添加成员</button></div>` +
        itemRows(v, () => "删除", (item) => ({ type: "set", key, member: item, delete: true }));
    } else if (v.type === "zset") {
      html += `<div style="display:flex;gap:8px;flex-wrap:wrap">
        <input id="rvZMember" placeholder="成员" style="width:200px">
        <input id="rvZScore" type="number" step="any" value="0" style="width:100px">
        <button class="primary" id="rvZAdd">添加/更新</button></div>` +
        itemRows(v, () => "删除", (item) => ({ type: "zset", key, member: item.split(" : ")[0], delete: true }));
    } else {
      html += '<div class="muted">该类型暂不支持在线编辑，可在 SQL/命令中处理</div>';
    }
    box.innerHTML = html;

    if (v.type === "string") {
      $("rvSaveString").onclick = () => postEdit({
        type: "string", key,
        value: $("rvString").value,
        ttl: Math.max(0, Number($("rdTTLInput")?.value) || 0)
      });
    } else if (v.type === "hash") {
      $("rvHashSet").onclick = () => {
        const field = $("rvHashField").value.trim();
        if (!field) { toast("请填写 field", "error"); return; }
        postEdit({ type: "hash", key, field, value: $("rvHashValue").value });
      };
      bindDeletes(item => ({ type: "hash", key, field: item.split(" : ")[0], delete: true }));
    } else if (v.type === "list") {
      $("rvListPush").onclick = () => postEdit({ type: "list", key, action: "push", value: $("rvListValue").value });
      bindDeletes(item => ({ type: "list", key, action: "remove", value: item }));
    } else if (v.type === "set") {
      $("rvSetAdd").onclick = () => {
        const member = $("rvSetMember").value.trim();
        if (!member) { toast("请填写成员", "error"); return; }
        postEdit({ type: "set", key, member });
      };
      bindDeletes(item => ({ type: "set", key, member: item, delete: true }));
    } else if (v.type === "zset") {
      $("rvZAdd").onclick = () => {
        const member = $("rvZMember").value.trim();
        if (!member) { toast("请填写成员", "error"); return; }
        postEdit({ type: "zset", key, member, score: Number($("rvZScore").value) || 0 });
      };
      bindDeletes(item => ({ type: "zset", key, member: item.split(" : ")[0], delete: true }));
    }
  }

  function bindDeletes(payloadFn) {
    $("rdEditArea").querySelectorAll("[data-rv-del]").forEach(b => {
      b.onclick = () => {
        const item = current.items[Number(b.dataset.rvDel)];
        postEdit(payloadFn(item));
      };
    });
  }

  function init() {
    D.onRedisValueLoaded = renderEditor;
    $("btnNewKey").addEventListener("click", () => {
      $("nkKey").value = "";
      $("nkValue").value = "";
      $("nkTTL").value = "0";
      $("keyModal").style.display = "flex";
    });
    $("btnCancelKey").addEventListener("click", () => { $("keyModal").style.display = "none"; });
    $("btnSaveKey").addEventListener("click", () => {
      const key = $("nkKey").value.trim();
      if (!key) { toast("请填写 Key", "error"); return; }
      postEdit({
        type: "string", key, value: $("nkValue").value,
        ttl: Math.max(0, Number($("nkTTL").value) || 0)
      }).then(() => {
        $("keyModal").style.display = "none";
        D.scanRedis(0);
      });
    });
  }

  D.initRedisEdit = init;
})(window.DBM);
