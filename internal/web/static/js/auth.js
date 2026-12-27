// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, toast, request, fail } = D;

  function showLogin(start) {
    $("authModal").style.display = "flex";
    const submit = async () => {
      try {
        await request("/login", {
          method: "POST",
          body: { username: $("auUser").value, password: $("auPass").value }
        });
        $("authModal").style.display = "none";
        toast("登录成功", "ok");
        start();
      } catch (e) { fail(e); }
    };
    $("btnAuthLogin").onclick = submit;
    $("auPass").onkeydown = e => { if (e.key === "Enter") submit(); };
    $("auUser").focus();
  }

  // Boots the app after checking optional session authentication.
  D.boot = async function (start) {
    try {
      const me = await request("/me");
      if (me.auth_required && !me.authenticated) {
        showLogin(start);
        return;
      }
    } catch (_) {
      // fall through to unauthenticated startup
    }
    start();
  };
})(window.DBM);
