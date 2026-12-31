// Release note formatting and localized area names.
const ISSUES = "https://github.com/yetone/magpie/issues/";
function noteBlocks(md) {
  const box = el("div", "wn-notes");
  box.dataset.noPii = ""; // public: the people named in them are thanked, no account of this user's
  const lines = String(md || "").split(/\r?\n/);
  let list = null;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const h = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
    const li = /^\s*[-*+]\s+(.*)$/.exec(line);
    let tb;
    if (h) {
      list = null;
      const area = h[1].length >= 3 && noteArea(h[2]);
      box.append(area ? el("div", "wn-h wn-h3 wn-area", t(area)) : inlineMD(el("div", "wn-h wn-h" + Math.min(h[1].length, 4)), tHeading(h[2])));
    } else if (li) {
      if (!list) box.append(list = el("ul"));
      list.append(inlineMD(el("li"), li[1]));
    } else if (!line.trim()) {
      list = null;
    } else if (list && /^\s{2,}\S/.test(line)) {
      inlineMD(list.lastElementChild, " " + line.trim());
    } else if ((tb = tableAt(lines, i))) {
      list = null;
      box.append(noteTable(tb));
      i = tb.end - 1;
    } else {
      list = null;
      box.append(inlineMD(el("p"), line.trim()));
    }
  }
  return box;
}

// tableAt reads a GitHub table starting at lines[i] (Dark_Modest on
// Discord: the performance releases' before/after numbers came as raw
// "| a | b |" lines): a header row, a delimiter row of as many cells
// (---, :--, --: or :-:), then rows up to a blank line or another block.
// Without a delimiter row that fits, it is null and the lines stay text.
// end: the first line after the table.
function tableAt(lines, i) {
  const head = lines[i], delim = lines[i + 1];
  if (delim === undefined || !head.includes("|") || !delim.includes("|")) return null;
  const cols = tableCells(head), marks = tableCells(delim);
  if (cols.length !== marks.length || !marks.every((c) => /^:?-+:?$/.test(c))) return null;
  const align = marks.map((c) => c.endsWith(":") ? (c.startsWith(":") ? "center" : "right") : c.startsWith(":") ? "left" : "");
  const rows = [];
  let end = i + 2;
  for (; end < lines.length; end++) {
    const l = lines[end];
    if (!l.trim() || /^\s{0,3}(#{1,6}\s|[-*+]\s|>|```|~~~)/.test(l)) break;
    const cells = tableCells(l).slice(0, cols.length);
    while (cells.length < cols.length) cells.push("");
    rows.push(cells);
  }
  return { cols, align, rows, end };
}

// tableCells is a table row's cells, trimmed: split at each "|" not
// escaped, the row's outer pipes dropped, "\|" read as a "|" in its cell.
function tableCells(line) {
  const s = line.trim(), cells = [];
  let c = "";
  for (let k = 0; k < s.length; k++) {
    if (s[k] === "\\" && s[k + 1] === "|") c += s[++k];
    else if (s[k] !== "|") c += s[k];
    else if (k > 0) { cells.push(c.trim()); c = ""; }
  }
  if (c.trim() || !s.endsWith("|") || s.endsWith("\\|")) cells.push(c.trim());
  return cells;
}

// noteTable draws tableAt's table, each cell through inlineMD, aligned as
// its delimiter says, in a box that scrolls sideways when it is wider
// than the dialog.
function noteTable(tb) {
  const wrap = el("div", "wn-tbl");
  const table = el("table");
  const row = (cells, tag) => {
    const tr = el("tr");
    cells.forEach((c, k) => {
      const td = inlineMD(el(tag), c);
      if (tb.align[k]) td.classList.add("wn-al-" + tb.align[k]);
      tr.append(td);
    });
    return tr;
  };
  const thead = el("thead"), tbody = el("tbody");
  thead.append(row(tb.cols, "th"));
  tbody.append(...tb.rows.map((r) => row(r, "td")));
  table.append(thead, tbody);
  wrap.append(table);
  return wrap;
}

// NOTE_ORDER: the merged notes' sections, what's new first
const NOTE_ORDER = ["Features", "Improvements", "Performance Improvements", "Bug Fixes", "Security", "Provider Changes", "Changes", "Documentation"];

// NOTE_AREAS: the areas a section's lines are grouped by (tw2k on X:
// under New features the lines were one heap), magpie's main parts first.
// The release notes name them with ### headings, in English or in the
// GUI's own words (site/notes.mjs AREAS, which has the same keys in the
// same order); a line with none goes under Other, last.
const NOTE_AREAS = ["Routing", "Agents", "Providers", "Plugins", "Usage", "Sessions", "Library", "Masking", "Artifacts", "Settings", "Interface", "Other"];
// NOTE_AREAS_ZH are their names in the notes' Chinese, which a page in
// Traditional Chinese reads too and has no Simplified words for.
const NOTE_AREAS_ZH = ["路由", "Agent", "供应商", "插件", "用量", "会话", "资源库", "脱敏", "Artifacts", "设置", "界面", "其他"];
// noteArea is the area key a heading's text names, in the notes' languages
// or the page's own, or ""
function noteArea(s) {
  const said = String(s).trim().replace(/[:：]$/, "").replace(/\s+/g, " ").toLowerCase();
  const words = Object.values(I18N);
  return NOTE_AREAS.find((k, i) => [k, NOTE_AREAS_ZH[i], ...words.map((d) => d[k])].some((w) => w?.toLowerCase() === said)) || "";
}

// mergedNotes draws many releases' notes as one (the owner: nine releases
// of a line each read as a scattered list): their bullets gathered under
// one heading per kind, New features first, each with the version it came
// in, newest first, and a line that says the range. A line outside a list
// is a bullet of its own; a release with no notes is left out.
// total: how many releases there are in all when the server kept only the
// newest (update.MostNotes), so 156 behind doesn't read "40 releases"
// (sujingshen on X).
function mergedNotes(releases, total = 0) {
  const secs = new Map();
  for (const r of releases) {
    const of = (k) => secs.get(k) || secs.set(k, []).get(k);
    // lead: the paragraph a table may follow, with only blank lines between
    let sec = null, li = null, lead = null, area = "";
    const put = (text) => {
      sec ??= of(t("Changes"));
      li = sec.some((b) => b.text === text) ? null : { text, v: r.version, area };
      if (li) sec.push(li);
    };
    const lines = String(r.notes || "").split(/\r?\n/);
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      const h = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
      const b = /^\s*[-*+]\s+(.*)$/.exec(line);
      let tb;
      if (h) {
        // an area's heading groups the lines of the section it is in
        const a = h[1].length >= 3 && noteArea(h[2]);
        if (a) area = a;
        else sec = of(tHeading(h[2])), area = "";
        li = lead = null;
      } else if (b) {
        put(b[1]);
        lead = null;
      } else if (!line.trim()) li = null;
      else if (li && /^\s{2,}\S/.test(line)) li.text += " " + line.trim();
      else if ((tb = tableAt(lines, i))) {
        // a table is kept whole, in the item of the paragraph it follows
        // (WeltAn_X on X: the change and its numbers are one change, and
        // the focus mustn't put them apart), else in one of its own
        if (lead && !lead.table) lead.table = tb;
        else {
          put(lines.slice(i, tb.end).join("\n"));
          if (li) li.table = tb, li.alone = true;
        }
        li = lead = null;
        i = tb.end - 1;
      } else {
        put(line.trim());
        lead = li;
      }
    }
  }
  const rank = (k) => { const i = NOTE_ORDER.findIndex((o) => t(o) === k); return i < 0 ? NOTE_ORDER.length : i; };
  const box = el("div", "wn-notes wn-merged");
  box.dataset.noPii = "";
  const vs = releases.map((r) => r.version);
  const span = total > vs.length
    ? t("{n} releases · the newest {m} shown, {from} – {to}", { n: total, m: vs.length, from: "v" + vs.at(-1), to: "v" + vs[0] })
    : t("{n} releases · {from} – {to}", { n: vs.length, from: "v" + vs.at(-1), to: "v" + vs[0] });
  box.append(el("div", "wn-span", span));
  for (const [k, items] of [...secs].filter(([, x]) => x.length).sort((a, b) => rank(a[0]) - rank(b[0]))) {
    const h = el("div", "wn-h wn-h2");
    h.append(k, el("span", "wn-n", String(items.length)));
    box.append(h);
    // by area when a release named them, in NOTE_AREAS' order, a line
    // with none under Other; as one list when none did (an older release)
    const grouped = items.some((it) => it.area);
    for (const a of grouped ? NOTE_AREAS : [""]) {
      const here = grouped ? items.filter((it) => (it.area || "Other") === a) : items;
      if (!here.length) continue;
      if (a) box.append(el("div", "wn-h wn-h3 wn-area", t(a)));
      const list = el("ul");
      for (const it of here) {
        const e = it.alone ? el("li", "wn-tli") : inlineMD(el("li"), it.text);
        // the version after the paragraph, as on every other line; a table
        // alone has it under the table
        if (!it.alone) e.append(el("span", "wn-v", "v" + it.v));
        if (it.table) e.append(noteTable(it.table));
        if (it.alone) e.append(el("span", "wn-v", "v" + it.v));
        list.append(e);
      }
      box.append(list);
    }
  }
  return box;
}

// inlineMD appends text to e with **bold**, `code`, [links](https://…),
// bare https:// links and #123 issue links; only http(s) addresses link.
function inlineMD(e, s) {
  const re = /\*\*(.+?)\*\*|`([^`]+)`|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)|(https?:\/\/[^\s<>)]+)|(^|[\s(\[])#(\d+)\b/g;
  let at = 0, m;
  while ((m = re.exec(s))) {
    if (m.index > at) e.append(s.slice(at, m.index));
    if (m[1] !== undefined) e.append(inlineMD(el("b"), m[1]));
    else if (m[2] !== undefined) e.append(el("code", "", m[2]));
    else if (m[3] !== undefined) e.append(noteLink(m[3], m[4]));
    else if (m[5] !== undefined) e.append(noteLink(m[5], m[5]));
    else e.append(m[6], noteLink("#" + m[7], ISSUES + m[7]));
    at = re.lastIndex;
  }
  if (at < s.length) e.append(s.slice(at));
  return e;
}

// a link in the notes opens in the browser, as the app's other links do
function noteLink(text, url) {
  const a = el("a", "wn-link", text);
  a.href = url;
  a.target = "_blank";
  a.rel = "noopener";
  a.onclick = (e) => { e.preventDefault(); e.stopPropagation(); api("open", { url }).catch(() => {}); };
  return a;
}
