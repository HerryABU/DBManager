// SPDX-License-Identifier: AGPL-3.0-or-later
(function (D) {
  const { $, esc, toast, request, fail, confirmBox, currentConn } = D;
  let cachedColumns = [];
  let editing = null; // { mode: 'insert'|'update', pk: {...} }

  function tablePath() {
    const c = currentConn();
    const schema = $("brSchema").value || "";
    const table = $("brTable").value || "";
    if (!c || c.type === "redis" || !table) return "";
    return `/connections/${encodeURIComponent(c.id)}/schemas/${encodeURIComponent(schema)}/tables/${encodeURIComponent(table)}`;
  }

  async function fetchColumns() {
    const base = tablePath();
    if (!base) return [];
    const s = await request(base + "/columns");
    cachedColumns = s.columns || [];
    return cachedColumns;
  }

  function castValue(col, raw) {
    if (raw === null || raw === undefined || raw === "") return null;
    const t = (col.type || "").toLowerCase();
    if (/int|serial|numeric|decimal|real|float|double|money/.test(t)) {
      const n = Number(raw);
      return Number.isNaN(n) ? raw : n;
    }
    if (/bool/.test(t)) return raw === "true" || raw === "1";
    return raw;
  }

  function openRowModal(row, columns, pkCols) {
    editing = row
      ? { mode: "update", pk: Object.fromEntries(pkCols.map(k => [k, row[k]])) }
      : { mode: "insert", pk: null };
    $("rowModalTitle").textContent = row ? "编辑行" : "新增行";
    $("rowFields").innerHTML = columns.map(col => {
      const val = row ? (row[col.name] ?? "") : "";
      const isNull = row && row[col.name] === null;
      return `<label>${esc(col.name)} <span class="muted">${esc(col.type)}</span>
        <input class="rf-val" data-col="${esc(col.name)}" value="${esc(val)}" ${isNull ? "disabled" : ""}>
        <span class="inline"><input type="checkbox" class="rf-null" data-col="${esc(col.name)}" ${isNull ? "checked" : ""}> NULL</span>
      </label>`;
    }).join("");
    $("rowFields").querySelectorAll(".rf-null").forEach(chk => {
      chk.addEventListener("change", () => {
        const inp = $("rowFields").querySelector(`.rf-val[data-col="${CSS.escape(chk.dataset.col)}"]`);
        if (inp) inp.disabled = chk.checked;
      });
    });
    $("rowModal").style.display = "flex";
  }

  async function saveRow() {
    const base = tablePath();
    if (!base || !editing) return;
    const values = {};
    $("rowFields").querySelectorAll(".rf-val").forEach(inp => {
      const col = cachedColumns.find(c => c.name === inp.dataset.col) || {};
      const isNull = $("rowFields").querySelector(`.rf-null[data-col="${CSS.escape(inp.dataset.col)}"]`)?.checked;
      values[inp.dataset.col] = isNull ? null : castValue(col, inp.value);
    });
    const body = editing.mode === "update" ? { pk: editing.pk, values } : { values };
    const method = editing.mode === "update" ? "PUT" : "POST";
    try {
      const res = await request(base + "/rows", { method, body });
      $("rowModal").style.display = "none";
      toast(`已保存（影响 ${res.affected} 行）`, "ok");
      await D.loadRows();
    } catch (e) { fail(e); }
  }

  async function deleteRow(pk) {
    const base = tablePath();
    if (!base) return;
    if (!(await confirmBox("确认删除该行？\n" + JSON.stringify(pk), "删除行确认"))) return;
    try {
      const res = await request(base + "/rows?pk=" + encodeURIComponent(JSON.stringify(pk)), { method: "DELETE" });
      toast(`已删除 ${res.affected} 行`, "ok");
      await D.loadRows();
    } catch (e) { fail(e); }
  }

  async function decorate() {
    const box = $("brResult");
    const table = box.querySelector("table");
    const base = tablePath();
    if (!table || !base) return;
    let columns;
    try { columns = await fetchColumns(); } catch (_) { return; }
    const pkCols = columns.filter(c => c.pk).map(c => c.name);
    if (!pkCols.length) return; // no PK: read-only in online editor

    const thead = table.querySelector("thead tr");
    if (thead && !thead.querySelector("th.row-ops")) {
      const th = document.createElement("th");
      th.className = "row-ops";
      th.textContent = "操作";
      thead.appendChild(th);
    }
    const heads = Array.from(table.querySelectorAll("thead th")).map(th => th.textContent).filter(h => h !== "操作");
    const rows = Array.from(table.querySelectorAll("tbody tr"));
    rows.forEach(tr => {
      if (tr.querySelector("td.row-ops")) return;
      const cells = Array.from(tr.querySelectorAll("td")).map(td => td.textContent);
      const row = Object.fromEntries(heads.map((h, i) => [h, cells[i]]));
      // restore numeric PK values from cached original rows when available
      const pk = Object.fromEntries(pkCols.map(k => [k, castValue(columns.find(c => c.name === k) || {}, row[k])]));
      const td = document.createElement("td");
      td.className = "row-ops";
      td.innerHTML = '<button class="mini" data-row-edit>编辑</button> <button class="mini" data-row-del>删除</button>';
      td.querySelector("[data-row-edit]").onclick = () => openRowModal(row, columns, pkCols);
      td.querySelector("[data-row-del]").onclick = () => deleteRow(pk);
      tr.appendChild(td);
    });
  }

  function init() {
    const origLoadRows = D.loadRows;
    D.loadRows = async function () {
      await origLoadRows();
      await decorate();
    };
    $("btnAddRow").addEventListener("click", async () => {
      try {
        const columns = await fetchColumns();
        if (!columns.length) { toast("请先选择表", "error"); return; }
        openRowModal(null, columns, columns.filter(c => c.pk).map(c => c.name));
      } catch (e) { fail(e); }
    });
    $("btnCancelRow").addEventListener("click", () => { $("rowModal").style.display = "none"; });
    $("btnSaveRow").addEventListener("click", saveRow);
  }

  D.initRowsEdit = init;
})(window.DBM);
