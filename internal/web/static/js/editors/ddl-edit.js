// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail, confirmBox, currentConn } = D;
  const TYPES = ["INTEGER", "TEXT", "REAL", "BLOB", "VARCHAR(255)", "BOOLEAN", "DATE", "TIMESTAMP", "NUMERIC(10,2)"];
  let pending = null; // { run: (force) => Promise }

  function basePath() {
    const c = currentConn();
    const schema = $("brSchema").value || "";
    if (!c || c.type === "redis") return "";
    return `/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables`;
  }

  async function call(fn, confirmText) {
    if (confirmText && !(await confirmBox(confirmText, "危险操作确认"))) return;
    try {
      await fn(false);
    } catch (e) {
      if (e.code === "confirmation_required") {
        if (await confirmBox("该操作具有破坏性，确认执行？", "危险操作确认")) {
          try { await fn(true); } catch (err) { fail(err); }
        }
        return;
      }
      fail(e);
    }
  }

  async function refreshAll() {
    await D.loadBrowserTables();
    await D.loadSchemaInfo();
    await D.loadTree();
  }

  function typeOptions(selected) {
    return TYPES.map(t => `<option value="${esc(t)}" ${t === selected ? "selected" : ""}>${esc(t)}</option>`).join("");
  }

  function openModal(title, html, run) {
    $("ddlTitle").textContent = title;
    $("ddlFields").innerHTML = html;
    pending = run;
    $("ddlModal").style.display = "flex";
  }

  function createTableForm() {
    const rowHtml = (name, type, pk, nullable) => `<div class="form-grid ddl-col" style="grid-template-columns:1fr 1fr auto auto auto">
      <input class="dc-name" placeholder="列名" value="${esc(name)}">
      <select class="dc-type">${typeOptions(type)}</select>
      <label class="inline"><input type="checkbox" class="dc-pk" ${pk ? "checked" : ""}> PK</label>
      <label class="inline"><input type="checkbox" class="dc-null" ${nullable ? "checked" : ""}> 可空</label>
      <input class="dc-default" placeholder="默认值" style="width:90px">
      <button class="mini" data-remove-col type="button">×</button>
    </div>`;
    openModal("新建表", `
      <label>表名 <input id="ddlTableName" placeholder="例如 users"></label>
      <div id="ddlColList" style="margin-top:10px;display:flex;flex-direction:column;gap:8px">
        ${rowHtml("id", "INTEGER", true, false)}
        ${rowHtml("name", "TEXT", false, true)}
      </div>
      <button class="mini" id="btnDDLAddColRow" type="button" style="margin-top:8px">+ 列</button>
    `, async () => {
      const name = $("ddlTableName").value.trim();
      const columns = Array.from(document.querySelectorAll("#ddlColList .ddl-col")).map(el => ({
        name: el.querySelector(".dc-name").value.trim(),
        type: el.querySelector(".dc-type").value,
        pk: el.querySelector(".dc-pk").checked,
        nullable: el.querySelector(".dc-null").checked,
        default: el.querySelector(".dc-default").value.trim()
      })).filter(c => c.name);
      if (!name || !columns.length) { toast("请填写表名和至少一列", "error"); return; }
      const res = await request(basePath(), { method: "POST", body: { name, columns } });
      toast(`已创建表 ${name}`, "ok");
      $("ddlModal").style.display = "none";
      $("brTable").value = name;
      await refreshAll();
      return res;
    });
    $("btnDDLAddColRow").onclick = () => {
      $("ddlColList").insertAdjacentHTML("beforeend", rowHtml("", "TEXT", false, true));
      bindRemoveCol();
    };
    bindRemoveCol();
  }

  function bindRemoveCol() {
    document.querySelectorAll("#ddlColList [data-remove-col]").forEach(b => {
      b.onclick = () => b.closest(".ddl-col").remove();
    });
  }

  function addColumnForm() {
    openModal("添加列", `<div class="form-grid">
      <label>列名 <input id="ddlColName" placeholder="例如 email"></label>
      <label>类型 <select id="ddlColType">${typeOptions("TEXT")}</select></label>
      <label>默认值 <input id="ddlColDefault" placeholder="可留空"></label>
      <label class="inline"><input type="checkbox" id="ddlColNull" checked> 可空</label>
    </div>`, async () => {
      const col = {
        name: $("ddlColName").value.trim(), type: $("ddlColType").value,
        default: $("ddlColDefault").value.trim(), nullable: $("ddlColNull").checked
      };
      if (!col.name) { toast("请填写列名", "error"); return; }
      await request(basePath() + "/" + encodeURIComponent($("brTable").value) + "/columns",
        { method: "POST", body: col });
      toast("已添加列", "ok");
      $("ddlModal").style.display = "none";
      await refreshAll();
    });
  }

  function createIndexForm() {
    openModal("创建索引", `<div class="form-grid">
      <label>索引名 <input id="ddlIdxName" placeholder="例如 idx_name"></label>
      <label>列名（逗号分隔） <input id="ddlIdxCols" placeholder="name, age"></label>
      <label class="inline"><input type="checkbox" id="ddlIdxUnique"> 唯一索引</label>
    </div>`, async () => {
      const name = $("ddlIdxName").value.trim();
      const columns = $("ddlIdxCols").value.split(",").map(s => s.trim()).filter(Boolean);
      if (!name || !columns.length) { toast("请填写索引名和列", "error"); return; }
      await request(basePath() + "/" + encodeURIComponent($("brTable").value) + "/indexes",
        { method: "POST", body: { name, columns, unique: $("ddlIdxUnique").checked } });
      toast("已创建索引", "ok");
      $("ddlModal").style.display = "none";
      await refreshAll();
    });
  }

  function decorateSchema() {
    const tables = $("brResult").querySelectorAll("table");
    if (tables.length < 1) return;
    // columns table
    addActionColumn(tables[0], "删除", async name => {
      await call(async force => {
        await request(`${basePath()}/${encodeURIComponent($("brTable").value)}/columns/${encodeURIComponent(name)}?force=${force}`, { method: "DELETE" });
        await refreshAll();
      }, `确认删除列「${name}」？`);
    });
    // indexes table
    if (tables.length >= 2 && $("brResult").textContent.includes("索引")) {
      addActionColumn(tables[1], "删除", async name => {
        await call(async force => {
          await request(`${basePath()}/${encodeURIComponent($("brTable").value)}/indexes/${encodeURIComponent(name)}?force=${force}`, { method: "DELETE" });
          await refreshAll();
        }, `确认删除索引「${name}」？`);
      });
    }
  }

  function addActionColumn(table, label, handler, onSuccess) {
    if (table.querySelector("th.ddl-ops")) return;
    const th = document.createElement("th");
    th.className = "ddl-ops";
    th.textContent = "操作";
    table.querySelector("thead tr").appendChild(th);
    table.querySelectorAll("tbody tr").forEach(tr => {
      const first = tr.querySelector("td");
      if (!first) return;
      const td = document.createElement("td");
      td.className = "ddl-ops";
      const btn = document.createElement("button");
      btn.className = "mini";
      btn.textContent = label;
      btn.onclick = async () => {
        await handler(first.textContent.trim());
        if (onSuccess) await refreshAll();
      };
      td.appendChild(btn);
      tr.appendChild(td);
    });
  }

  function init() {
    const origSchema = D.loadSchemaInfo;
    D.loadSchemaInfo = async function () { await origSchema(); decorateSchema(); };

    $("btnCreateTable").addEventListener("click", createTableForm);
    $("btnAddColumn").addEventListener("click", addColumnForm);
    $("btnCreateIndex").addEventListener("click", createIndexForm);
    $("btnDropTable").addEventListener("click", () => {
      const table = $("brTable").value;
      if (!table) { toast("请先选择表", "error"); return; }
      call(force => request(`${basePath()}/${encodeURIComponent(table)}?force=${force}`, { method: "DELETE" })
        .then(async () => {
          toast(`已删除表 ${table}`, "ok");
          await refreshAll();
          await D.loadRows();
        }), `确认删除整张表「${table}」？此操作不可撤销！`);
    });
    $("btnCancelDDL").addEventListener("click", () => { $("ddlModal").style.display = "none"; });
    $("btnSaveDDL").addEventListener("click", async () => {
      if (!pending) return;
      try { await pending(); } catch (e) { fail(e); }
    });
  }

  D.initDDLEdit = init;
})(window.DBM);
