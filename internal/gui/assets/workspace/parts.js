import {dateKey, byRecent} from "./model.js";

export const zh = () => /^zh/i.test(document.documentElement.lang || locale);
export const tr = (cn,en) => zh() ? cn : t(en);
export const esc = v => String(v ?? "").replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[c]);
export const stamp = value => value ? new Date(value).toLocaleString(zh() ? "zh-CN":"en", {month:"short",day:"numeric",hour:"2-digit",minute:"2-digit",hour12:false}) : "";
export const stage = () => ({
  planned:tr("待开始","Planned"), analysis:tr("分析中","Analysis"), developing:tr("开发中","Developing"),
  developed:tr("待验证","Ready to verify"), verifying:tr("验证中","Verifying"), blocked:tr("已阻塞","Blocked"),
  cancelled:tr("已取消","Cancelled"), fix:tr("待修复","Fix needed"), recheck:tr("待复验","Recheck"),
  completed:tr("已完成","Completed"),
});
export const verdicts = () => ({pending:t("Pending"),pass:t("Passed"),fail:t("Not passed"),
  recheck:t("Needs recheck"),skip:t("Skip")});
export const deliveries = () => ({unknown:tr("未知","Unknown"),committed:tr("已提交","Committed"),uncommitted:tr("未提交","Not committed"),unpushed:tr("未推送","Not pushed"),
  pushed:tr("已推送","Pushed"),pending:tr("待合并","Open MR"),merged:tr("已合并","Merged"),deployed:tr("已部署","Deployed"),failed:tr("失败","Failed")});
function tone(key) {
  return ["completed","pass","passed","deployed"].includes(key) ? "green" : ["blocked","fail","fix","failed","overdue"].includes(key) ? "red" :
    ["recheck","developed","uncommitted","unpushed","pending","carry"].includes(key) ? "orange" :
    ["cancelled","planned","unknown"].includes(key) ? "gray" : "blue";
}
export function badge(key, words=stage()) {
  return `<span class="ws-tag ws-${tone(key)}">${esc(words[key] || key)}</span>`;
}
const paths = {
  folder:"M2 16V4h6l2 2h8v10zM2 9h16",
  person:"M13.5 5.8a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0ZM3 17.7c0-8 14-8 14 0",
  team:"M10 6a3 3 0 1 1-6 0 3 3 0 0 1 6 0ZM2 17v-1a5 4 0 0 1 10 0v1m1-14a3 3 0 0 1 0 6m1 3q4 .5 4 5",
  monitor:"M2 3.5h16v10H2zM10 14v2.5m-4 0h8",
  document:"M4 2h8l4 4v12H4zM11 2v5h5M7 10h6m-6 4h4",
  flow:"M2 7h5v6H2zM13 2h5v5h-5zM13 13h5v5h-5zM7 10h3m3-5h-3v10h3",
  shield:"M10 2l7 3v5c0 4-4 7-7 8-3-1-7-4-7-8V5zM7 10l2 2 4-4",
  plug:"M7 2v4m6-4v4M4 6h12v3a6 6 0 0 1-12 0zM10 15v3",
  copy:"M7 7h10v10H7zM13 4V3H3v10h1",
  moon:"M17.4 12A7.7 7.7 0 0 1 8 2.6 7.7 7.7 0 1 0 17.4 12Z",
  down:"M5 8l5 5 5-5",sync:"M17 8A7 7 0 0 0 5 5l-2 2m0-5v5h5M3 12a7 7 0 0 0 12 3l2-2m0 5v-5h-5",
  upload:"M10 13V2m-4 4 4-4 4 4M3 12v5h14v-5",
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
  return `<button type="button" data-ws="${key}" data-id="${esc(id)}" data-tip="${esc(text)}" aria-label="${esc(text)}" class="ws-icon">${icon(glyph)}</button>`;
}
export function heading(title,actions="",sub="") {
  return `<header class="ws-head"><div class="ws-line"><h1>${esc(title)}</h1>${sub}</div><div class="ws-line">${actions}</div></header>`;
}
export function empty(title,cta="",glyph="done") {
  return `<div class="ws-empty"><span>${icon(glyph,23)}</span>${esc(title)}${cta}</div>`;
}
export function folderHue(id) {
  return [169,214,262,29,193,343][Array.from(id).reduce((h,c)=>(h*31+c.charCodeAt(0))>>>0,0)%6];
}
export function folder(id,n) {
  const hue=folderHue(id);
  return `<span aria-hidden="true" class="ws-folder" style="--hue:${hue}"><i></i><i></i><i></i><b></b>${n==null?"":`<em>${n}</em>`}</span>`;
}

export function segments(name,items,chosen,label,{tabs=false,field=false,glyphs,disabled=[]}={}) {
  const value=Object.hasOwn(items,chosen)?chosen:Object.keys(items)[0];
  const layout=name==="layout",glyph=k=>layout?k:glyphs?.[k];
  const action=field?"data-choice":`data-ws="${tabs?"tab":"segment"}"`;
  return `<div class="${tabs?"ws-tabs":"ws-segments"}${layout?" ws-layout":""}" data-group="${name}" role="${tabs?"tablist":"radiogroup"}" aria-label="${esc(label)}">
    ${field?`<input type="hidden" name="${name}" value="${esc(value)}">`:""}
    ${Object.entries(items).map(([k,title])=>`<button type="button" ${action} data-id="${esc(k)}"${disabled.includes(k)?" disabled":""}
      role="${tabs?"tab":"radio"}" aria-${tabs?"selected":"checked"}="${k===value}" tabindex="${k===value?0:-1}">
      ${k===value?`<i data-indicator="${name}"></i>`:""}${glyph(k)?icon(glyph(k)):""}${esc(title)}</button>`).join("")}</div>`;
}

export function filterChip(name,items,value,label=Object.values(items)[0]) {
  return `<button type="button" class="ws-chip" aria-haspopup="menu" aria-expanded="false" aria-label="${esc(label)}" data-pick="${name}"
    data-options="${esc(JSON.stringify(items))}" data-value="${esc(value)}"><span>${esc(Object.hasOwn(items,value)?items[value]:Object.values(items)[0])}</span>${icon("down",13)}</button>`;
}
export const count = n => `<small class="ws-count">${n}</small>`;
export function progress(t) {
  function bar(label, done=0,total=0,k) {
    const pct = total ? Math.round(100*done/total) : 0;
    return `<div class="ws-meter"><div>${label} <span>${done}/${total} · ${total ? pct+"%" : "—"}</span></div>
      <div class="ws-track"><i style="width:${pct}%" class="${k}"></i></div></div>`;
  }
  return `<div class="ws-progress">${bar(tr("开发","Dev"), t.devDone,t.devTotal,"ws-dev")}${bar(tr("验证","Checks"), t.verifyDone,t.verifyTotal,"ws-verified")}</div>`;
}
export function segmentField(name,items,value,label,disabled) {
  return `<div class="ws-field ws-segment-field">${esc(label)}${segments(name,items,value,label,{field:true,disabled})}</div>`;
}
export function optionText(name,value,title) {
  const dot=name==="stage" || name==="deliveryStatus";
  return `${dot?`<i aria-hidden="true" class="ws-dot ws-${tone(value)}"></i>`:""}<span>${esc(title)}</span>`;
}
export function select(name,items,chosen,label,required=false) {
  const value=Object.hasOwn(items,chosen)?chosen:Object.keys(items)[0]??"";
  return `<ws-select data-options="${esc(JSON.stringify(items))}"><label class="ws-field">${esc(label)}
    <input type="hidden" name="${name}" value="${esc(value)}"${required?" required":""}>
    <button type="button" class="ws-select" aria-haspopup="listbox" aria-expanded="false" aria-label="${esc(label)}">
      <span class="ws-value"></span>${icon("down",16)}</button></label></ws-select>`;
}
export function field(name,label,value="",type="text",extra="") {
  return `<label class="ws-field">${esc(label)}${type==="textarea" ? `<textarea name="${name}" rows="3" ${extra}>${esc(value)}</textarea>` :
    `<input type="${type}" name="${name}" value="${esc(value)}" aria-label="${esc(label || name)}" ${extra}>`}</label>`;
}
export const projectOptions = projects => Object.fromEntries(projects.map(p=>[p.id,p.name]));
export function taskRow(t,p,{draggable=false,card=false,extra="",compact=false}={}) {
  const blocked=t.stage==="blocked", next=blocked?t.summary:t.next||t.summary;
  const late=t.dueDate && t.dueDate<dateKey() && t.stage!=="completed";
  const project=[p?.name,t.feature].filter(Boolean).join(" · ");
  const date=late?tr("逾期 ","Overdue ")+t.dueDate:t.planDate||t.dueDate&&tr("截止 ","Due ")+t.dueDate;
  const plan=iconBtn("plan",tr("调整排期","Reschedule"),"date",t.id);
  const meta=`<span class="ws-meta">${project?`<span>${esc(project)}</span>`:""}
    ${!card && date?`<span class="${late?"ws-late":""}">${esc(date)}</span>`:""}${extra}${badge(t.stage)}</span>`;
  return `<div class="ws-task${card?" ws-tile":""}${blocked?" ws-blocked":""}" data-stage="${esc(t.stage)}" data-item="${esc(t.id)}" ${draggable?"data-movable":""}>
    <button type="button" data-ws="task" data-id="${esc(t.id)}" class="ws-open">
      ${card && blocked?`<span class="ws-block">${icon("alert")}${esc(next||stage().blocked)}</span>`:""}
      <span class="ws-body"><strong>${esc(t.title)}</strong>
      ${next && !compact && !(card&&blocked)?`<span class="ws-next">${esc(next)}</span>`:""}
      ${compact && p && project?`<small>${esc(project)}</small>`:""}</span>
      ${compact?badge(t.stage):meta}${card?progress(t):""}</button>
    ${compact?extra:card?`<div class="ws-foot"><small class="${late?"ws-late":""}">${esc(date||tr("未排期","Unscheduled"))}</small>${plan}</div>`:
      `<div class="ws-tail">${plan}${iconBtn("verify",tr("记录验证","Log check"),"done",t.id)}</div>`}</div>`;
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
