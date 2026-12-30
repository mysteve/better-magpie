// node --test internal/gui/tests/workspace-reports.test.cjs
const {test} = require("node:test");
const assert = require("node:assert/strict");
const {period, selectRecords, reportMarkdown, reportDocx} = require("../assets/workspace/reports.js");

const date = day => new Date(2026,5,day,12,0,0).toISOString();
const screenshot = "baa4004d-8cbe-49e1-b946-1a18e61dfb13.png";
const base = {
  projectId:"p",taskId:"a",title:"登录",type:"progress",assistant:"Codex",stage:"developing",
  devDone:0,devTotal:1,verifyDone:0,verifyTotal:2,
};
const project = {id:"p", name:"控制台",group:"内部",tags:["客户端"]};
const state = {
  projects:[project,{id:"q",name:"其他项目"}],
  // Today's live state must never be the source of period-end numbers.
  tasks:[{id:"a",title:"后来改名",stage:"completed",summary:"已上线",verifyDone:2}],
  records:[
    {...base,id:"1",at:date(1),summary:"完成原型"},
    {...base,id:"2",at:date(8),summary:"完成登录接口",devDone:1,stage:"developed",next:"等待联调"},
    {...base,id:"3",at:date(9),summary:"完成登录接口",devDone:1,stage:"developed",sessionId:"session-2"},
    {...base,id:"4",at:date(10),title:"登录表单",taskId:"b",parentId:"a",summary:"表单完成",
      devDone:2,devTotal:2,stage:"developed",next:"联调",assistant:"Claude"},
    {...base,id:"5",at:date(15),type:"verify",check:"联调",verdict:"pass",evidence:"返回 200",
      stage:"completed",devDone:2,devTotal:2,verifyDone:2,attachmentId:screenshot},
    {...base,id:"6",at:date(16),type:"delivery",stage:"completed",summary:"发布到生产"},
    {...base,id:"7",at:date(10),projectId:"q",taskId:"c",title:"手册",source:"manual",assistant:"",summary:"更新示例"},
  ],
};
const week = {from:"2026-06-08",to:"2026-06-14",projectIds:["p"],style:"summary"};

test("period presets use local calendar days, Monday to today, including a year boundary",()=>{
  const now = new Date(2026,0,4,0,5);
  assert.deepEqual(period("week",now),{from:"2025-12-29",to:"2026-01-04"});
  assert.deepEqual(period("today",now),{from:"2026-01-04",to:"2026-01-04"});
  assert.equal(period("year",now).from,"2026-01-01");
  assert.equal(period("month",now).from,"2026-01-01");
  const records = [new Date(2026,0,3,23,59),new Date(2026,0,4),new Date(2026,0,4,23,59,59,999),new Date(2026,0,5)]
    .map((d,id) => ({...base,id,at:d.toISOString()}));
  assert.deepEqual(selectRecords({records},period("today",now)).rows.map(r=>r.id),[2,1]);
});

test("period end uses historical snapshots, not future deployments, live tasks or later checks",()=>{
  const selected = selectRecords(state,week);
  assert.equal(selected.groups.length,1);
  assert.equal(selected.groups[0].snapshot.id,"4");
  const md = reportMarkdown(selected,week);
  assert.equal((md.match(/### 登录/g) || []).length,1);
  assert.equal((md.match(/完成登录接口/g) || []).length,1);
  assert.match(md,/表单完成/);
  assert.match(md,/待验证 · 开发 2\/2 \(100%\) · 验证 0\/2 \(0%\)/);
  assert.doesNotMatch(md,/后来改名|返回 200|发布到生产|完成原型|已上线|其他项目/);
});

test("filters select contributions while keeping the real main-task snapshot",()=>{
  const f = {...week,group:"内部",tag:"客户端",type:"progress",assistant:"Codex",task:"a"};
  const s = selectRecords(state,f,new Set(["3"]));
  assert.deepEqual(s.rows.map(r=>r.id),["3","2"]);
  assert.deepEqual(s.groups[0].entries.map(r=>r.id),["2"]);
  assert.equal(s.groups[0].snapshot.devTotal,2);
  assert.doesNotMatch(reportMarkdown(s,f),/表单完成/);
  assert.equal(selectRecords(state,{...f,tag:"不存在"}).rows.length,0);
  assert.equal(selectRecords(state,{...f,group:"不存在"}).rows.length,0);
  assert.equal(selectRecords(state,f,new Set(["2","3"])).groups.length,0);
  assert.deepEqual(selectRecords(state,{...week,projectIds:["q","p"],assistant:"manual"}).rows.map(r=>r.id),["7"]);
});

test("verification descriptions and evidence are opt-in and scoped to the period",()=>{
  const f = {...week,from:"2026-06-15",to:"2026-06-15",style:"detail"};
  const s = selectRecords(state,f);
  assert.match(reportMarkdown(s,f),/联调 · 通过/);
  assert.doesNotMatch(reportMarkdown(s,f),/200|api\/workspace/);
  const md = reportMarkdown(s,{...f,evidence:true,screenshots:true},false);
  assert.match(md,/Verification · 2|Verification 2\/2/);
  assert.match(md,/返回 200/);
  assert.ok(md.includes("api/workspace/evidence/"+screenshot));
  assert.doesNotMatch(md,/发布到生产|表单完成/);
});

test("out-of-order writes and sub-millisecond updates use actual event time",()=>{
  const at = date(9).split(".")[0];
  const records = ["000004","000001","000003"].map((id,i) => ({...base,at:at+"."+id+"Z",id,verifyDone:i}));
  assert.equal(selectRecords({records}).groups[0].snapshot.id,"000004");
});

test("optional report sections and deselected follow-up text do not leak into the report",()=>{
  const records = [
    {...base,id:"1",at:date(9),summary:"实现登录",next:"确认浏览器版本"},
    {...base,id:"2",at:date(10),type:"verify",stage:"fix",check:"联调",verdict:"fail",summary:"失败原因"},
    {...base,id:"3",at:date(11),type:"verify",check:"视觉检查",verdict:"pass",evidence:"实测通过"},
    {...base,id:"4",at:date(12),next:"未选中的后续计划",summary:"未选中的记录"},
  ];
  const selected = selectRecords({records},week,new Set(["4"]));
  const md = reportMarkdown(selected,{...week,showIssues:false,showVerification:false,showProgress:false});
  assert.match(md,/实现登录/);
  assert.match(md,/确认浏览器版本/);
  assert.doesNotMatch(md,/截至期末|未选中|失败原因|视觉检查/);
  const issues = reportMarkdown(selected,{...week,showWork:false,showVerification:false,showNext:false});
  assert.match(issues,/失败原因/);
  assert.doesNotMatch(issues,/实现登录|下一步|视觉检查/);
});

test("assistant-supplied text cannot inject remote Markdown images or invalid evidence paths",()=>{
  const records = [{...base,at:date(9),id:"unsafe",summary:"![test](https://example.com/pixel) <script>",attachmentId:"../../other.png"}];
  const md = reportMarkdown(selectRecords({records}),{...week,screenshots:true});
  assert.ok(!md.includes("![") && !md.includes("<script>") && !md.includes("other.png"));
});

test("DOCX is a real OOXML ZIP with escaped text, style runs and embedded evidence",async()=>{
  const doc = reportDocx(`# 进度 & <结果>\n- [截图](api/workspace/evidence/${screenshot})`,
    new Map([[screenshot,{width:8,height:8,data:Uint8Array.of(1,2,3)}]]));
  const bytes = Buffer.from(await doc.arrayBuffer());
  const files = new Map();
  let i = 0;
  while (bytes.readUInt32LE(i) === 0x04034b50) {
    const n = bytes.readUInt16LE(i+26), end = i+30+n;
    const body = bytes.subarray(end,end+bytes.readUInt32LE(i+18));
    files.set(bytes.subarray(i+30,end).toString(),body);
    i = end+body.length;
  }
  assert.equal(bytes.readUInt32LE(i),0x02014b50);
  assert.equal(bytes.readUInt32LE(bytes.length-22),0x06054b50);
  assert.equal(bytes.readUInt16LE(bytes.length-12),files.size);
  assert.match(files.get("word/document.xml").toString(),/进度 &amp; &lt;结果&gt;/);
  assert.match(files.get("word/document.xml").toString(),/r:embed="img1"/);
  assert.ok(files.get("word/_rels/document.xml.rels").toString().includes(screenshot));
  assert.deepEqual([...files.get("word/media/"+screenshot)],[1,2,3]);
});
