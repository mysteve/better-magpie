import {filterChip} from "./parts.js";
import {dateKey} from "./model.js";

const kinds = {
  task: ["任务", "Task"], progress: ["进展", "Progress"],
  verify: ["验证", "Verification"], delivery: ["交付", "Delivery"],
};
const stages = {
  planned: ["待开始", "Planned"], analysis: ["分析中", "Analyzing"],
  developing: ["开发中", "In development"], developed: ["待验证", "Ready to verify"],
  verifying: ["验证中", "Verifying"], blocked: ["已阻塞", "Blocked"],
  fix: ["待修复", "Needs a fix"], recheck: ["待复验", "Needs rechecking"],
  completed: ["已完成", "Completed"], cancelled: ["已取消", "Cancelled"],
};
const verdicts = {
  pending: ["待验证", "Pending"], pass: ["通过", "Passed"], fail: ["未通过", "Failed"],
  recheck: ["待复验", "Recheck"], skip: ["免验证", "Waived"],
};
const rowText = (map, key, zh) => map[key]?.[zh ? 0 : 1] || key || (zh ? "未记录" : "Unknown");
const mainId = r => r.parentId || r.taskId;
const author = r => r.assistant || (r.source === "manual" ? "manual" : "mcp");
const authorName = (id, zh) => id === "manual" ? (zh ? "本人" : "Me") : id === "mcp" ? "MCP" : id;
const clock = at => new Date(at).toTimeString().slice(0, 5);
const source = id => /^[0-9a-f-]{36}\.(png|jpeg)$/.test(id) ? "api/workspace/evidence/"+id : "";
const text = s => String(s || "").replace(/\s+/g, " ").trim();
// Escape Markdown supplied by tasks or assistants. Only the renderer creates links.
const md = s => text(s).replace(/([\\`*_[\]<>])/g, "\\$1");
const fraction = at => (at.match(/\.(\d+)/)?.[1] || "").padEnd(9, "0").slice(3, 9);

export function period(range, now = new Date()) {
  const start = new Date(now);
  if (range === "week") start.setDate(start.getDate() - (start.getDay()+6)%7);
  if (range === "month") start.setDate(1);
  if (range === "year") start.setMonth(0,1);
  return {from:dateKey(start), to:dateKey(now)};
}

// Each event carries the main task's development and verification counters.
// Never read today's mutable task summary, checks or deliveries for an old report.
export function selectRecords(state, filters = {}, excluded = new Set()) {
  const {from, to, projectIds, group, tag, task, assistant, type} = filters;
  const projects = new Map((state.projects || []).map(p => [p.id, p]));
  const ordered = (state.records || []).filter(r => Number.isFinite(Date.parse(r.at)))
    .slice().sort((a,b) => Date.parse(a.at)-Date.parse(b.at) || fraction(a.at)-fraction(b.at));
  const end = new Map(), titles = new Map(), groups = new Map(), rows = [];
  for (const r of ordered) {
    const day = dateKey(r.at);
    if (to && day > to) break;
    const project = projects.get(r.projectId);
    if (projectIds?.length && !projectIds.includes(r.projectId) ||
        group && project?.group !== group || tag && !project?.tags?.includes(tag) ||
        task && mainId(r) !== task) continue;

    const key = JSON.stringify([r.projectId, mainId(r)]);
    // Even a filtered-out update changes the truthful period-end snapshot.
    end.set(key, r);
    if (!r.parentId && r.title) titles.set(key, r.title);
    if (from && day < from || assistant && author(r) !== assistant || type && r.type !== type) continue;
    rows.push(r);
    if (excluded.has(r.id)) continue;
    if (!groups.has(key)) groups.set(key, {project, id:mainId(r), entries:[]});
    groups.get(key).entries.push(r);
  }
  for (const [key, item] of groups) {
    item.snapshot = end.get(key);
    item.title = titles.get(key) || item.entries[0].feature || item.entries[0].title;
  }
  return {rows:rows.reverse(), groups:[...groups.values()]};
}

function progress(done,total,zh) {
  return total > 0 ? `${done}/${total} (${Math.round(done*100/total)}%)` : (zh ? "未设置" : "Not set");
}

function eventText(r, zh, evidence) {
  if (zh && r.type === "delivery") {
    const labels={unknown:"未知",committed:"已提交",uncommitted:"未提交",unpushed:"未推送",pushed:"已推送",pending:"待合并",merged:"已合并",deployed:"已部署",failed:"失败"};
    return text(r.summary).replace(/ · (unknown|committed|uncommitted|unpushed|pushed|pending|merged|deployed|failed)$/,(_,key)=>" · "+labels[key]);
  }
  if (r.type !== "verify") return text(r.summary) || rowText(stages, r.stage, zh);
  return [r.check, rowText(verdicts, r.verdict, zh), r.summary, evidence && r.evidence].filter(Boolean).map(text).join(" · ");
}

export function reportMarkdown(selection, options, zh = true) {
  const {from, to, style, audience, screenshots, evidence, showProgress, showNext} = options;
  const detail = style === "detail" || style === "technical";
  const byProject = new Map();
  for (const group of selection.groups) {
    const key = group.entries[0].projectId;
    if (!byProject.has(key)) byProject.set(key, []);
    byProject.get(key).push(group);
  }
  const title = zh ? "工作汇报" : "Work report";
  const lines = [`# ${title}`,"",from === to ? from : `${from} – ${to}`,""];
  if (audience) lines.push((zh ? "汇报对象 · " : "For · ")+md(audience), "");
  for (const items of byProject.values()) {
    lines.push("## "+md(items[0].project?.name || (zh ? "待归类" : "Unclassified")), "");
    for (const {entries, title, snapshot:r} of items) {
      lines.push("### "+md(title));
      const sent = new Set();
      for (const event of entries) {
        const issue = event.verdict === "fail" || event.stage === "blocked";
        if (issue ? options.showIssues === false :
          event.type === "verify" ? options.showVerification === false : options.showWork === false) continue;
        const summary = eventText(event, zh, evidence);
        const body = [detail && event.parentId && event.title, summary].filter(Boolean).map(md).join(" · ");
        const meta = [dateKey(event.at),clock(event.at),authorName(author(event),zh),rowText(kinds,event.type,zh)];
        const line = detail ? meta.map(md).join(" · ")+" — "+body : body;
        if (line && !sent.has(line)) lines.push("- "+line);
        sent.add(line);
        const url = source(event.attachmentId);
        if (screenshots && url && !sent.has(url)) {
          lines.push(`- [${zh ? "验证截图" : "Screenshot"}](${url})`);
          sent.add(url);
        }
        if (style === "technical" && event.sessionId) {
          lines.push("  - "+(zh ? "会话 " : "Session ")+md(event.sessionId));
        }
      }
      if (showProgress !== false) {
        const dev = progress(r.devDone, r.devTotal,zh);
        const verify = progress(r.verifyDone,r.verifyTotal,zh);
        lines.push("", [zh ? "截至期末" : "Period end",rowText(stages,r.stage,zh),
          (zh ? "开发 " : "Development ")+dev, (zh ? "验证 " : "Verification ")+verify].join(" · "));
      }
      const next = entries.findLast(e => e.next)?.next;
      if (showNext !== false && next && !["completed","cancelled"].includes(r.stage)) {
        lines.push("",(zh ? "下一步 · " : "Next · ")+md(next));
      }
      lines.push("");
    }
  }
  return lines.join("\n");
}


// The preview understands only our generated headings, lists and evidence
// references. Edited text never becomes untrusted markup, HTML or remote URLs.
function paragraphs(markdown) {
  return markdown.split(/\r?\n/).map(line => {
    const link = line.match(/^- \[([^\]]+)\]\(api\/workspace\/evidence\/([0-9a-f-]{36}\.(?:png|jpeg))\)$/);
    if (link) return {image:link[2], value:link[1]};
    const h = line.match(/^(#{1,3}) /)?.[1].length || 0;
    const bullet = /^\s*- /.test(line);
    const value = line.slice(h ? h+1 : 0).replace(/^\s*- /,"").replace(/\\([\\`*_[\]<>])/g, "$1");
    return {h,bullet,value};
  }).filter(row => row.value);
}

// Minimal stored ZIP, with UTF-8 filenames and no compression dependency.
// Used for OOXML and portable Markdown when the selection includes images.
function archive(files, type) {
  const utf8 = new TextEncoder(), contents = [], directory = [];
  const header = n => new DataView(new ArrayBuffer(n));
  const put = (view,i,v) => view.setUint32(i,v,true);
  const short = (view,i,v) => view.setUint16(i,v,true);
  let offset = 0, length = 0;
  for (const [name,body] of files) {
    const path = utf8.encode(name);
    const data = typeof body === "string" ? utf8.encode(body) : body;
    let crc = -1;
    for (const byte of data) {
      crc ^= byte;
      for (let i=0;i<8;i++) crc = (crc>>>1) ^ (crc&1 ? 0xedb88320 : 0);
    }
    const local = header(30), entry = header(46);
    put(local,0,0x04034b50);
    short(local,4,20);
    short(local,6,0x800);
    short(local,12,33);
    put(local,14,~crc);
    put(local,18,data.length);
    put(local,22,data.length);
    short(local,26,path.length);
    put(entry,0,0x02014b50);
    short(entry,4,20);
    new Uint8Array(entry.buffer,6,26).set(new Uint8Array(local.buffer,4));
    put(entry,42,offset);
    contents.push(local,path,data);
    directory.push(entry,path);
    offset += local.byteLength + path.length + data.length;
    length += entry.byteLength + path.length;
  }
  const end = header(22);
  put(end,0,0x06054b50);
  short(end,8,files.size);
  short(end,10,files.size);
  put(end,12,length);
  put(end,16,offset);
  return new Blob([...contents,...directory,end],{type});
}

const xmlText = value => value.replace(/[\x00-\x08\x0b\x0c\x0e-\x1f]/g,"").replaceAll("&","&amp;").replaceAll("<","&lt;").replaceAll(">","&gt;");

export function reportDocx(markdown, images = new Map()) {
  const files = new Map();
  const office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
  const rels = items => `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${items}</Relationships>`;
  const art = "http://schemas.openxmlformats.org/drawingml/2006/";
  files.set("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
    <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
    <Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>
    <Default Extension="jpeg" ContentType="image/jpeg"/>
    <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`);
  files.set("_rels/.rels", rels(`<Relationship Id="doc" Type="${office}/officeDocument" Target="word/document.xml"/>`));
  const media = [];
  const body = paragraphs(markdown).map(({h,bullet,value,image}) => {
    if (image && images.has(image)) {
      const {data,width,height} = images.get(image);
      const scale = Math.min(5486400/width, 3200400/height, 9525);
      const size = `cx="${Math.round(width*scale)}" cy="${Math.round(height*scale)}"`;
      const n = media.length+1;
      media.push(`<Relationship Id="img${n}" Type="${office}/image" Target="media/${image}"/>`);
      files.set("word/media/"+image,data);
      return `<w:p><w:r><w:drawing><wp:inline><wp:extent ${size}/><wp:docPr id="${n}" name="Evidence ${n}"/>
       <a:graphic><a:graphicData uri="${art}picture"><pic:pic>
       <pic:nvPicPr><pic:cNvPr id="${n}" name="${image}"/><pic:cNvPicPr/></pic:nvPicPr>
       <pic:blipFill><a:blip r:embed="img${n}"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>
       <pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext ${size}/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>
       </pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`;
    }
    const size = [21,36,29,24][h || 0];
    return `<w:p><w:pPr>${h ? "<w:keepNext/>" : ""}<w:spacing w:before="${h ? 220 : 0}" w:after="90"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Segoe UI" w:hAnsi="Segoe UI" w:eastAsia="Microsoft YaHei"/>${h ? "<w:b/>" : ""}<w:color w:val="${h === 2 ? "00796A" : "20282C"}"/><w:sz w:val="${size}"/></w:rPr>
      <w:t xml:space="preserve">${bullet ? "• " : ""}${xmlText(value)}${image ? " · "+source(image) : ""}</w:t></w:r></w:p>`;
  }).join("");
  if (media.length) files.set("word/_rels/document.xml.rels",rels(media.join("")));
  files.set("word/document.xml",`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="${office}"
    xmlns:wp="${art}wordprocessingDrawing" xmlns:a="${art}main" xmlns:pic="${art}picture">
    <w:body>${body}<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1300" w:bottom="1300" w:left="1350" w:right="1350"/></w:sectPr></w:body></w:document>`);
  return archive(files,"application/vnd.openxmlformats-officedocument.wordprocessingml.document");
}

async function exportFile(markdown, kind, filename, tr) {
  const images = new Map();
  let bytes = 0;
  for (const {image} of paragraphs(markdown)) {
    if (!image || images.has(image)) continue;
    const response = await fetch(source(image));
    if (!response.ok) throw new Error(tr("找不到所选截图，请检查附件。","A selected screenshot is unavailable."));
    const blob = await response.blob();
    bytes += blob.size;
    if (bytes > 64 * 1024 * 1024) throw new Error(tr("截图超过 64 MB，请分批导出。","Screenshots exceed 64 MB. Export fewer at once."));
    const bitmap = await createImageBitmap(blob);
    images.set(image,{data:new Uint8Array(await blob.arrayBuffer()),width:bitmap.width,height:bitmap.height});
    bitmap.close();
  }
  let file;
  if (kind === "docx") {
    file = reportDocx(markdown,images);
  } else if (images.size) {
    const files = new Map([[filename+".md", markdown]]);
    for (const [name,image] of images) files.set(source(name),image.data);
    file = archive(files,"application/zip");
    kind = "zip";
  } else file = new Blob([markdown],{type:"text/markdown;charset=utf-8"});
  if (window.bootPrefs?.web === false) {
    const response = await fetch("api/workspace/report?name="+encodeURIComponent(filename+"."+kind),{
      method:"POST", body:file, headers:{"Content-Type":"application/octet-stream"},
    });
    const result = await response.json();
    if (!response.ok || !result.path) throw new Error(result.error || tr("导出失败","Export failed"));
    return result.path;
  }
  const a = document.createElement("a");
  a.download = filename+"."+kind;
  a.href = URL.createObjectURL(file);
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href),60000);
}


const defaults = () => ({
  range:"week", ...period("week"), projectIds:[], group:"", tag:"", task:"", type:"", assistant:"",
  style:"summary", audience:"", evidence:false, screenshots:false, showProgress:true, showNext:true,
  showIssues:true, showWork:true, showVerification:true,
});
// Keep manual edits and exclusions in memory across workspace refreshes.
// Only explicitly saved filter/template preferences go to browser storage.
const savedKey = "bw.report.templates";
let view;
function newView() {
  let templates = [];
  try {
    const raw = JSON.parse(localStorage.getItem(savedKey));
    if (Array.isArray(raw)) templates = raw.filter(item => item && typeof item.name === "string" && Array.isArray(item.values?.projectIds));
  } catch {}
  return {filters:defaults(), templates, excluded:new Set(), composing:false, edit:false, draft:null, options:false, extra:false};
}

export function renderReports(root,state,ctx) {
  view ||= newView();
  if (ctx.weekly) {
    view.filters.range="week";
    view.composing=true;
  }
  const {zh, heading, notify, openTask, escape:esc} = ctx;
  const tr = (cn,en) => zh ? cn : en;
  const projects = state.projects || [];
  const projectById = new Map(projects.map(p => [p.id, p]));
  const unique = values => [...new Set(values.filter(Boolean))].sort().map(v => [v,v]);
  const button = (id,label,primary=false,inactive=false) =>
    `<button type="button" data-wr="${id}" class="ws-btn ${primary ? "ws-primary" : ""}" ${inactive ? "disabled" : ""}>${esc(label)}</button>`;
  const check = (key,label) => `<label class="wr-check"><input type="checkbox" data-filter="${key}" ${view.filters[key] ? "checked" : ""}>${esc(label)}</label>`;
  const select = (key,label,values,blank=true) => {
    const choices = blank ? [["",label],...values] : values;
    return filterChip(key,Object.fromEntries(choices),view.filters[key]||"",label);
  };
  const shot = (image,label) => `<button type="button" class="wr-link" data-ws="image" data-id="${esc(image)}">${esc(label)}</button>`;
  const filters = () => {
    const f = view.filters;
    const chooseDate = (key,label) => `<label>${label} <input type="date" data-filter="${key}" value="${esc(f[key])}" required></label>`;
    const preset = select("range", tr("时间范围","Date range"),[
      ["today",tr("今天","Today")], ["week",tr("本周","This week")], ["month",tr("本月","This month")],
      ["year",tr("本年","This year")], ["custom",tr("自定义","Custom")]], false);
    const pick = f.projectIds.length === 1 ? projectById.get(f.projectIds[0])?.name :
      f.projectIds.length ? tr(`${f.projectIds.length} 个项目`,`${f.projectIds.length} projects`) : "";
    const project = `<details class="wr-projects"><summary>${esc(pick || tr("全部项目","All projects"))}</summary>
      <div class="wr-menu">${button("all-projects",tr("全部项目","All projects"))}${projects.map(p =>
        `<label class="wr-check"><input type="checkbox" data-project="${esc(p.id)}" ${f.projectIds.includes(p.id) ? "checked" : ""}>${esc(p.name)}</label>`).join("")}</div></details>`;
    const assistants = unique((state.records || []).map(author)).map(([id])=>[id,authorName(id,zh)]);
    const more = view.extra ? `<div class="wr-controls">
      ${select("group",tr("所有分组","All groups"),unique(projects.map(p => p.group)))}
      ${select("tag",tr("所有标签","All tags"),unique(projects.flatMap(p => p.tags || [])))}
      ${select("task",tr("全部任务","All tasks"),(state.tasks || []).filter(t => !t.parentId).map(t => [t.id,t.title]))}
      ${button("reset",tr("重置筛选","Reset filters"))}</div>` : "";
    return `<div class="wr-controls">${preset}${project}${select("assistant",tr("全部助手","All assistants"),assistants)}
      ${select("type",tr("全部类型","All types"),Object.keys(kinds).map(k=>[k,rowText(kinds,k,zh)]))}
      ${button("extra",view.extra ? tr("收起","Less") : (f.group || f.tag || f.task) ? tr("更多筛选 · 已选","More · active") : tr("更多筛选","More filters"))}
      </div>${f.range === "custom" ? `<div class="wr-controls">${chooseDate("from",tr("从","From"))}${chooseDate("to",tr("至","To"))}</div>` : ""}${more}`;
  };

  function timeline(rows,valid) {
    if (!valid) return `<p class="wr-empty" role="alert">${tr("请填写完整时间范围，开始日期不得晚于结束日期。","Enter valid dates with the start on or before the end.")}</p>`;
    if (!rows.length) return `<div class="wr-empty">${tr("没有匹配的工作记录","No matching records")}</div>`;
    let day = "", out = "";
    const chosen = rows.filter(r => !view.excluded.has(r.id)).length;
    if (view.composing) out += `<label class="wr-check wr-all"><input type="checkbox" data-all ${chosen === rows.length ? "checked" : ""}>${tr("全选","Select all")} · ${chosen}/${rows.length}</label>`;
    for (const r of rows) {
      if (day !== dateKey(r.at)) {
        day = dateKey(r.at);
        out += `<h2 class="wr-day">${day}</h2>`;
      }
      const title = r.summary || r.title || r.check;
      const meta = [projectById.get(r.projectId)?.name || tr("待归类","Unclassified"),
        rowText(kinds,r.type,zh),authorName(author(r),zh)].map(esc).join(" · ");
      out += `<article class="wr-row">
        ${view.composing ? `<input type="checkbox" aria-label="${esc(title)}" data-record="${esc(r.id)}" ${view.excluded.has(r.id) ? "" : "checked"}>` : ""}
        <time datetime="${esc(r.at)}">${clock(r.at)}</time>
        <button type="button" class="wr-open" data-task="${esc(mainId(r))}">
          <span>${esc(["verify","delivery"].includes(r.type) ? eventText(r,zh,false) : title)}</span><small>${meta}</small>
        </button>${source(r.attachmentId) ? shot(r.attachmentId,tr("截图","Image")) : ""}
      </article>`;
    }
    return out;
  }

  function optionsPanel() {
    const names = tr(["本人","直属领导","客户","技术团队"],["Myself","Manager","Client","Engineering team"]);
    const templates = view.templates.map((item,i)=>[String(i),item.name]);
    return `<div class="wr-controls">
      ${select("style",tr("汇报模板","Format"),[["summary",tr("简洁汇报","Summary")],["detail",tr("详细汇报","Detailed")],["technical",tr("技术说明","Technical")]],false)}
      ${templates.length ? select("template",tr("已存模板","Saved templates"),templates) : ""}
      ${button("options",view.options ? tr("收起选项","Less") : tr("汇报选项","Options"))}
      </div>${view.options ? `<div class="wr-options">
        ${select("audience",tr("汇报对象","Audience"),names.map(v => [v,v]))}
        <div class="wr-controls">${check("showWork",tr("工作内容","Work"))}${check("showVerification",tr("验证结果","Checks"))}
        ${check("showIssues",tr("问题","Issues"))}${check("showProgress",tr("期末进度","Period end"))}${check("showNext",tr("后续计划","Next steps"))}
        ${check("evidence",tr("验证说明","Evidence"))}${check("screenshots",tr("验证截图","Screenshots"))}</div>
        <div class="wr-controls"><input data-name maxlength="40" placeholder="${tr("模板名称","Template name")}" aria-label="${tr("模板名称","Template name")}">
        ${button("save",tr("保存模板","Save template"))}</div></div>` : ""}`;
  }

  function preview(markdown) {
    return paragraphs(markdown).map(({h,bullet,value,image}) => {
      if (image) return shot(image,value);
      if (h) return `<h${h+1}>${esc(value)}</h${h+1}>`;
      return `<p class="${bullet ? "wr-item" : ""}">${esc(value)}</p>`;
    }).join("");
  }

  let selection, generated, output;
  function draw() {
    const f = view.filters;
    if (f.range !== "custom") Object.assign(f,period(f.range));
    const valid = f.from && f.to && f.from <= f.to;
    selection = valid ? selectRecords(state,f,view.excluded) : {rows:[],groups:[]};
    const composing = view.composing;
    generated = selection.groups.length ? reportMarkdown(selection,f,zh) : "";
    output = view.draft ?? generated;
    const dirty = view.draft !== null && output !== generated;
    const actions = button("compose",composing ? tr("返回时间线","Back to history") : tr("生成汇报","Create report"),!composing,!composing && !selection.rows.length);
    const panel = !composing ? "" : `<aside class="wr-panel">
      ${optionsPanel()}
      <div class="wr-title"><strong>${view.edit ? tr("编辑汇报","Edit report") : tr("汇报预览","Preview")}</strong>
        <div class="wr-controls">${dirty ? button("regenerate",tr("重新生成","Regenerate")) : ""}
        ${button("edit",view.edit ? tr("预览","Preview") : tr("编辑","Edit"),false,!output && !view.edit)}</div></div>
      ${dirty ? `<small class="wr-draft">${tr("已保留手动修改，重新生成后才会应用新的筛选。","Your edits are preserved. Regenerate to apply filter changes.")}</small>` : ""}
      ${view.edit ? `<textarea class="wr-editor" aria-label="Markdown" spellcheck="false">${esc(output)}</textarea>` :
        `<section class="wr-paper">${output ? preview(output) : tr("勾选左侧记录生成汇报","Select records to generate a report")}</section>`}
      <footer class="wr-controls">${button("copy",tr("复制","Copy"),true,!output)}${button("md","Markdown",false,!output)}
        ${button("docx","Word",false,!output)}${button("print",tr("打印 / PDF","Print / PDF"),false,!output)}</footer>
    </aside>`;
    const top = root.querySelector(".wr-history")?.scrollTop || 0;
    const focused = document.activeElement;
    const keep = root.contains(focused) && ["record","project","filter","pick","wr","all"].find(k => k in focused.dataset);
    const projectOpen = root.querySelector(".wr-projects")?.open;
    root.innerHTML = heading(tr("工作记录","Work history"),actions)+`<div class="wr-root">${filters()}
      <div class="wr-body ${composing ? "wr-split" : ""}"><section class="wr-history">${timeline(selection.rows,valid)}</section>${composing?`<div class="wr-grip" role="separator" tabindex="0" aria-orientation="vertical" aria-label="${tr("调整预览宽度","Resize preview")}" aria-valuemin="32" aria-valuemax="68"></div>`:""}${panel}</div></div>`;
    if(composing) ctx.reportDivider(root.querySelector(".wr-grip"));
    root.querySelector(".wr-history").scrollTop = top;
    if (projectOpen) root.querySelector(".wr-projects").open = true;
    const all = root.querySelector("[data-all]");
    if (all) all.indeterminate = !all.checked && selection.groups.length > 0;
    if (keep) [...root.querySelectorAll("[data-"+keep+"]")].find(el => el.dataset[keep] === focused.dataset[keep])?.focus({preventScroll:true});
  }


  const update = (r,checked) => checked ? view.excluded.delete(r.id) : view.excluded.add(r.id);
  // Reuse the workspace page without accumulating delegated listeners.
  view.listeners?.abort();
  view.listeners = new AbortController();
  const listener = {signal:view.listeners.signal};
  root.addEventListener("input",e => {
    if (e.target.matches(".wr-editor")) {
      view.draft = output = e.target.value;
      for (const b of root.querySelectorAll(".wr-panel footer button")) b.disabled = !output.trim();
    }
  },listener);
  root.addEventListener("change",e => {
    const el = e.target;
    const {project,record,pick} = el.dataset;
    const filter=pick||el.dataset.filter;
    const value=pick?el.dataset.value:el.value;
    if (el.hasAttribute("data-all")) {
      for (const row of selection.rows) update(row,el.checked);
    } else if (record) update({id:record},el.checked);
    else if (project) {
      const ids = new Set(view.filters.projectIds);
      if (el.checked) ids.add(project);
      else ids.delete(project);
      view.filters.projectIds = [...ids];
    } else if (filter === "template") {
      if (!value) return;
      view.filters = {...defaults(),...view.templates[Number(value)].values};
      view.excluded.clear();
    } else if (filter) view.filters[filter] = el.type === "checkbox" ? el.checked : value;
    else return;
    draw();
  },listener);
  root.addEventListener("click",async e => {
    const menu = root.querySelector(".wr-projects");
    if (menu?.open && !menu.contains(e.target)) menu.open = false;
    const el = e.target.closest("[data-wr],[data-task]");
    if (!el || el.disabled) return;
    if (el.dataset.task) return openTask(el.dataset.task);
    const key = el.dataset.wr;
    try {
      switch (key) {
        case "all-projects":
          view.filters.projectIds = [];
          menu.open = false;
          break;
        case "compose":
          view.composing = !view.composing;
          if(view.composing) return ctx.feedback(tr("生成中","Generating"),async()=>{
            await new Promise(resolve=>requestAnimationFrame(resolve));
            draw();
            return tr("汇报已生成","Report ready");
          }).catch(statusErr);
          break;
        case "extra": case "options": case "edit":
          view[key] = !view[key];
          break;
        case "regenerate":
          if (!window.confirm(tr("放弃手动修改，按所选记录重新生成？","Discard your edits and regenerate from selected records?"))) return;
          view.draft = null;
          view.edit = false;
          break;
        case "reset":
          view.filters = defaults();
          view.excluded.clear();
          break;
        case "save": {
          const name = root.querySelector("[data-name]").value.trim();
          if (!name) return notify(tr("请填写模板名称","Enter a template name"));
          const next = view.templates.filter(item => item.name !== name);
          next.push({name,values:{...view.filters}});
          localStorage.setItem(savedKey,JSON.stringify(next));
          view.templates = next;
          notify(tr("模板已保存","Template saved"));
          break;
        }
        case "copy":
          if (typeof window.copyQuietly === "function") {
            if (!await window.copyQuietly(output) && !window.copyByCommand?.(output)) {
              throw new Error(tr("复制失败，请在编辑框中选中内容复制。","Copy failed. Select the text in the editor to copy it."));
            }
          } else await navigator.clipboard.writeText(output);
          return notify(tr("汇报已复制","Work report copied"));
        case "md": case "docx": {
          el.disabled = true;
          const path = await exportFile(output,key,"better-workspace-"+view.filters.from+"-"+view.filters.to,tr);
          if (path) notify(tr("已保存至 ","Saved to ")+path);
          return;
        }
        case "print": {
          const paper = document.createElement("section");
          paper.className = "wr-print";
          paper.innerHTML = preview(output);
          for (const button of paper.querySelectorAll("[data-ws=image]")) {
            const image = document.createElement("img");
            image.src = source(button.dataset.id);
            image.alt = button.textContent;
            button.replaceWith(image);
          }
          document.body.append(paper);
          try {
            await Promise.all([...paper.querySelectorAll("img")].map(img => img.decode()));
            window.print();
          } finally { paper.remove(); }
          return;
        }
        default: return;
      }
      draw();
    } catch (err) {
      notify(err.message || tr("操作失败","Operation failed"));
    } finally {
      if (key === "md" || key === "docx") el.disabled = false;
    }
  },listener);
  draw();
}
