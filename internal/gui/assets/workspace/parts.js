import {dateKey, byRecent} from "./model.js";

export const zh = () => /^zh/i.test(document.documentElement.lang || locale);
export const tr = (cn,en) => zh() ? cn : en;
export const esc = v => String(v ?? "").replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[c]);
export const stamp = value => value ? new Date(value).toLocaleString(zh() ? "zh-CN":"en", {month:"short",day:"numeric",hour:"2-digit",minute:"2-digit",hour12:false}) : "";
export const stage = () => ({
  planned:tr("待开始","Planned"), analysis:tr("分析中","Analysis"), developing:tr("开发中","Developing"),
  developed:tr("待验证","Ready to verify"), verifying:tr("验证中","Verifying"), blocked:tr("已阻塞","Blocked"),
  cancelled:tr("已取消","Cancelled"), fix:tr("待修复","Fix needed"), recheck:tr("待复验","Recheck"),
  completed:tr("已完成","Completed"),
});
export const verdicts = () => ({pending:tr("待验证","Pending"),pass:tr("通过","Passed"),fail:tr("失败","Failed"),
  recheck:tr("待复验","Recheck"),skip:tr("免验","Waived")});
export const deliveries = () => ({unknown:tr("未知","Unknown"),uncommitted:tr("未提交","Not committed"),unpushed:tr("未推送","Not pushed"),
  pushed:tr("已推送","Pushed"),pending:tr("待合并","Open MR"),merged:tr("已合并","Merged"),deployed:tr("已部署","Deployed"),failed:tr("失败","Failed")});
export function badge(key, words=stage()) {
  const tone = ["completed","pass","deployed"].includes(key) ? "green" : ["blocked","fail","fix","failed","overdue"].includes(key) ? "red" :
    ["recheck","developed","uncommitted","unpushed","pending","carry"].includes(key) ? "orange" :
    ["cancelled","planned","unknown"].includes(key) ? "gray" : "blue";
  return `<span class="ws-tag ws-${tone}">${esc(words[key] || key)}</span>`;
}
const paths = {
  plus:"M10 3v14M3 10h14",right:"m8 5 5 5-5 5",close:"M5 5 15 15M15 5 5 15",arrow:"M4 16 16 4M5 4h11v11",
  expand:"M8 3H3v5M12 3h5v5M8 17H3v-5m9 5h5v-5",date:"M3 5h14v12H3zM3 9h14M6 3v4m8-4v4M7 12h1m3 0h1",
  task:"M2 8 10 4l8 4-8 4zM2 12l8 4 8-4",alert:"M10 6v5m0 3v.1M2 10a8 8 0 1 1 16 0 8 8 0 0 1-16 0",
  done:"M5 10l3 3 7-7M2 10a8 8 0 1 1 16 0 8 8 0 0 1-16 0",work:"M3 3h14v14H3zM7 3v14M3 8h14",
  board:"M2 3h16v14H2zM7.5 3v14M12.5 3v14",list:"M3 5h1m3 0h10M3 10h1m3 0h10M3 15h1m3 0h10",
  card:"M3 3h5v5H3zM3 12h5v5H3zM12 12h5v5h-5zM12 3h5v5h-5z",search:"M2 8a6 6 0 1 1 12 0A6 6 0 1 1 2 8m11 5 5 5",
};
export function icon(key,size=16) {
  return `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[key]}"/></svg>`;
}
export function action(key, label, id="", cls="", glyph="") {
  return `<button type="button" class="ws-btn ${cls}" data-ws="${key}" data-id="${esc(id)}">${glyph ? icon(glyph) : ""}${esc(label)}</button>`;
}
export function iconBtn(key,text,glyph,id="") {
  return `<button type="button" data-ws="${key}" data-id="${esc(id)}" title="${esc(text)}" aria-label="${esc(text)}" class="ws-icon">${icon(glyph)}</button>`;
}
export function heading(title,actions="",sub="") {
  return `<header class="ws-head"><div class="ws-line"><h1>${esc(title)}</h1>${sub}</div><div class="ws-line">${actions}</div></header>`;
}
export function empty(title,cta="",glyph="done") {
  return `<div class="ws-empty"><span>${icon(glyph,23)}</span>${esc(title)}${cta}</div>`;
}
export function folder(id) {
  return `<span aria-hidden="true" class="ws-folder" style="--hue:${[168,214,256,28,192][parseInt(id[0],16)%5] || 168}"><i></i></span>`;
}
export const count = n => `<small class="ws-count">${n}</small>`;
export function progress(t) {
  function bar(label, done,total,k) {
    const pct = total ? Math.round(100*done/total) : 0;
    return `<div class="ws-meter"><div>${label} <span>${done}/${total} · ${total ? pct+"%" : "—"}</span></div>
      <div class="ws-track"><i style="width:${pct}%" class="${k}"></i></div></div>`;
  }
  return `<div class="ws-progress">${bar(tr("开发","Dev"), t.devDone,t.devTotal,"ws-dev")}${bar(tr("验证","Checks"), t.verifyDone,t.verifyTotal,"ws-verified")}</div>`;
}
export const options = (items,value) => Object.entries(items).map(([k,v]) =>
  `<option value="${esc(k)}"${k===value?" selected":""}>${esc(v)}</option>`).join("");
export function select(name,items,value,label="",extra="") {
  return `<label class="ws-field">${esc(label)}<select name="${name}" aria-label="${esc(label || Object.values(items)[0])}" ${extra}>${options(items,value)}</select></label>`;
}
export function field(name,label,value="",type="text",extra="") {
  return `<label class="ws-field">${esc(label)}${type==="textarea" ? `<textarea name="${name}" rows="3" ${extra}>${esc(value)}</textarea>` :
    `<input type="${type}" name="${name}" value="${esc(value)}" aria-label="${esc(label || name)}" ${extra}>`}</label>`;
}
export const projectOptions = projects => Object.fromEntries(projects.map(p=>[p.id,p.name]));
export function taskRow(t,p,{draggable=false,card=false,extra="",compact=false}={}) {
  const next = t.stage==="blocked" ? t.summary : t.next || t.summary;
  const late = t.dueDate && t.dueDate<dateKey() && t.stage!=="completed";
  return `<div class="ws-task${card?" ws-tile":""}" data-item="${esc(t.id)}" draggable="${draggable}">
    <button type="button" data-ws="task" data-id="${esc(t.id)}" class="ws-open">
      ${card || compact ? "" : `<span class="ws-symbol">${icon("task",18)}</span>`}
      <span class="ws-body"><strong>${esc(t.title)}</strong><small>${esc([p?.name,t.feature].filter(Boolean).join(" · "))}</small>
      ${next && !compact ? `<span class="ws-next">${esc(next)}</span>` : ""}
      ${late ? `<small class="ws-late">${tr("已逾期","Overdue")} · ${esc(t.dueDate)}</small>` : ""}
      </span>${badge(t.stage)}</button>${extra}</div>`;
}
export const imageSrc = id => "api/workspace/evidence/"+encodeURIComponent(id);
export function timeline(records) {
  return `<div class="ws-timeline">${records.sort(byRecent).map(r=>`<article>
    <small>${esc([stamp(r.at),r.assistant || (r.source==="mcp"?"MCP":tr("手工","Manual")),r.sessionId].filter(Boolean).join(" · "))}</small>
    <div class="ws-line">${esc(r.check || r.title)} ${r.verdict?badge(r.verdict,verdicts()):r.stage?badge(r.stage):""}</div>
    ${r.summary || r.evidence ? `<p>${esc(r.evidence || r.summary)}</p>`:""}
    ${r.next?`<p>${tr("下一步","Next")} · ${esc(r.next)}</p>`:""}
    ${r.attachmentId ? `<button type="button" class="ws-shot" data-ws="image" data-id="${esc(r.attachmentId)}"><img loading="lazy" alt="${esc(r.check)}" src="${imageSrc(r.attachmentId)}"></button>` : ""}
    </article>`).join("") || empty(tr("暂无记录","No records yet"))}</div>`;
}
