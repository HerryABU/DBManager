// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, toast, request, fail } = D;

  function showLabel(el, visible) {
    const l = el.closest("label");
    if (l) l.style.display = visible ? "" : "none";
  }

  function openPasswordModal(opts) {
    const o = opts || {};
    const t = o.type;
    if (t === "sqlite") { toast("SQLite 不支持密码", "error"); return; }
    if (!t) { toast("未知的数据库类型", "error"); return; }
    $("pwdTitle").textContent = "修改密码 · " + (o.connectionName || o.host || t);
    $("pwTypeLabel").value = t;
    $("pwServer").value = (o.host || "") + (o.port ? ":" + o.port : "");
    $("pwUser").value = o.user || "";
    $("pwOld").value = "";
    $("pwTarget").value = t === "redis" ? "" : (o.user || "");
    $("pwNew").value = "";
    $("pwConfirm").value = "";
    $("pwForm").dataset.type = t;
    $("pwForm").dataset.connectionId = o.connectionId || "";
    $("pwForm").dataset.host = o.host || "";
    $("pwForm").dataset.port = o.port || "";
    $("pwForm").dataset.user = o.user || "";
    showLabel($("pwUser"), t !== "redis");
    showLabel($("pwTarget"), t !== "redis");
    $("pwOld").placeholder = o.connectionId ? "留空使用已保存连接的密码" : "当前密码";
    $("pwOld").closest("label").firstChild.textContent = t === "redis" ? "当前 Redis 密码 " : "当前管理员密码 ";
    $("pwTarget").placeholder = t === "postgres" ? "例如 postgres" : "例如 root";
    $("pwHint").textContent = t === "redis"
      ? "Redis：修改 requirepass 密码，并同步更新本工具中该服务器的已保存 Redis 连接密码。"
      : "修改后将同步更新本工具中匹配该服务器与账号的已保存连接密码。";
    $("pwdModal").style.display = "flex";
  }

  async function submit(e) {
    e.preventDefault();
    const form = $("pwForm");
    const t = form.dataset.type;
    const np = $("pwNew").value, cf = $("pwConfirm").value;
    if (!np) { toast("请输入新密码", "error"); return; }
    if (np !== cf) { toast("两次输入的新密码不一致", "error"); return; }
    const body = {
      type: t,
      new_password: np,
      host: form.dataset.host || "",
      port: Number(form.dataset.port) || 0,
      user: $("pwUser").value.trim(),
      password: $("pwOld").value
    };
    if (form.dataset.connectionId) body.connection_id = form.dataset.connectionId;
    if (t !== "redis") body.target_user = $("pwTarget").value.trim();
    try {
      const res = await request("/password/change", { method: "POST", body });
      $("pwdModal").style.display = "none";
      const extra = res.updated_connections ? `（已同步 ${res.updated_connections} 个已保存连接）` : "";
      toast((res.message || "密码已修改") + extra, "ok");
      await D.loadConnections();
      if (D.loadDbManage) await D.loadDbManage();
    } catch (err) { fail(err); }
  }

  function init() {
    $("btnCancelPwd").addEventListener("click", () => { $("pwdModal").style.display = "none"; });
    $("pwForm").addEventListener("submit", submit);
  }

  D.openPasswordModal = openPasswordModal;
  D.initPassword = init;
})(window.DBM);
