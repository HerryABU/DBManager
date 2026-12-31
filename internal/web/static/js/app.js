// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  D.onSelectConnection = function (c) {
    if (c && c.type === "ssh") {
      D.switchTab("remote");
      D.selectRemoteConn(c.id);
      return;
    }
    D.switchTab(c && c.type === "redis" ? "redis" : "sql");
    if (!c) return;
    if (c.type === "redis") D.scanRedis();
    else {
      D.loadTree();
      D.loadBrowserSchemas();
    }
  };

  document.addEventListener("DOMContentLoaded", function () {
    D.boot(function () {
      D.$("tabs").addEventListener("click", e => {
        const b = e.target.closest("button[data-tab]");
        if (b) D.switchTab(b.dataset.tab);
      });
      D.initConnections();
      if (D.initPassword) D.initPassword();
      if (D.initDbManage) D.initDbManage();
      D.initSQL();
      D.initBrowser();
      D.initRedis();
      if (D.initScan) D.initScan();
      if (D.initRemote) D.initRemote();
      if (D.initDiscover) D.initDiscover();
      if (D.initRowsEdit) D.initRowsEdit();
      if (D.initDDLEdit) D.initDDLEdit();
      if (D.initRedisEdit) D.initRedisEdit();
      D.loadConnections();
    });
  });
})(window.DBM);
