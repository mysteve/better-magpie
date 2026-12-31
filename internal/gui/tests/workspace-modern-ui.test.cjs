const test=require("node:test");
const assert=require("node:assert/strict");
const path=require("node:path");
const fs=require("node:fs");
const {chromium}=require("playwright");
const {server}=require("./app-pages.cjs");
const {dateKey}=require("../assets/workspace/model.js");

test("Workspace sources never create a native select",()=>{
  const dir=path.join(__dirname,"../assets/workspace");
  for(const file of fs.readdirSync(dir).filter(f=>f.endsWith(".js"))) {
    const source=fs.readFileSync(path.join(dir,file),"utf8");
    const match=source.match(/<select\b|(?:createElement|\bel)\(\s*["'`]select["'`]/i);
    assert.equal(match?.[0],undefined,file+" creates a native select");
  }
});

function fixture() {
  const now=new Date(), today=dateKey(now);
  const at=n=>new Date(now.getFullYear(),now.getMonth(),now.getDate(),16-n,26).toISOString();
  const projects=["实训平台","教学工作站","声幕 Studio","开发者工具"].map((name,i)=>({
    id:"p"+i,name,group:i<2?"教学产品":"个人项目",favorite:i===0,updatedAt:at(i),directory:"D:/dev/"+i,repo:"studio-"+i,
  }));
  const tasks=[
    ["完善操作手册评分","developing","核对评分详情和日志入口","智能评阅"],
    ["检查字幕时间轴","recheck","复测长句与静音片段","语音识别"],
    ["对齐项目导出格式","planned","确认字段顺序和换行规则","文档导出"],
    ["课程详情页联调","blocked","等待测试环境恢复","课程管理"],
    ["归档验证截图","completed","","验收"],
    ["更新实训环境镜像","developed","运行启动检查","沙箱"],
    ["梳理接口变更","analysis","整理本周接口变更清单","工作汇报"],
    ["同步快捷键配置","completed","","偏好设置"],
    ["优化日志列表","developing","检查筛选和分页","日志"],
  ].map(([title,stage,next,feature],i)=>({
    title,id:"t"+i,stage,development:stage,next,feature,summary:stage==="blocked"?next:"",projectId:"p"+[0,2,1,1,0,0,3,3,2][i],
    updatedAt:at(i),checks:[],devDone:[2,3,0,1,3,2,0,2,1][i],devTotal:[3,3,1,2,3,2,1,2,2][i],
    verifyDone:[1,2,0,1,4,0,0,1,0][i],verifyTotal:[4,3,1,3,4,2,1,1,3][i],
    planDate:i<3?today:"",completedAt:stage==="completed"?at(i):"",
  }));
  const deliveries=["platform-api","teacher-web","student-web","studio","shortcuts"].map((repo,i)=>({
    id:"d"+i,repo,projectId:i<3?"p0":i===3?"p2":"p3",taskId:i<3?"t4":i===3?"t8":"t7",
    status:["merged","pending","unpushed","unpushed","deployed"][i],branch:"feat/review",commit:"86d23a"+i,
    mr:i<2?"!"+(410+i):"",mrUrl:i<2?"https://example.org/mr/"+i:"",
    pipelineStatus:i===1?"failed":i<2?"passed":"unknown",pipelineError:i===1?"单元测试失败 · 2 项检查未通过":"",
    environment:"dev",version:"1.2.3",syncSource:"GitLab",syncedAt:at(0),at:at(i),
  }));
  const records=tasks.map((t,i)=>({...t,taskId:t.id,id:"r"+i,summary:t.title,assistant:i%2?"Claude":"Codex",type:"progress",at:at(i)}));
  return {tasks,projects,deliveries,records,settings:{templates:{},excludedDirectories:[],excludedProjects:[]}};
}

async function setup(t,width=1360,lang="zh",dirty=false) {
  const browser=await chromium.launch({channel:"chromium"});
  const page=await browser.newPage({viewport:{width,height:width===480?760:860},reducedMotion:"no-preference"});
  const errors=[],calls=[],state=fixture();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  if(dirty) await page.addInitScript(()=>{
    localStorage["magpie.navOrder"]=JSON.stringify(["library","agents","records","projects","usage","today","agents","gone"]);
    localStorage["magpie.navHidden"]=JSON.stringify(["tasks","library"]);
    localStorage["magpie.navLayout"]="top";
  });
  page.on("pageerror",e=>errors.push(e.stack||e.message));
  page.on("request",r=>{if(!r.url().startsWith("http://magpie.test/")) errors.push(r.url());});
  t.after(async()=>{await browser.close();assert.deepEqual(errors,[]);});
  await page.route("**/*",server(lang));
  await page.route("**/api/providers*",r=>r.fulfill({json:{providers:[],presets:[],excluded:[],plugins:[],gateway:{running:true,url:"http://127.0.0.1:3455",calls:[]}}}));
  await page.route("**/api/settings",r=>r.fulfill({json:{lang,theme:r.request().postDataJSON()?.theme||"light"}}));
  await page.route("**/api/workspace*",async r=>{
    const req=r.request();
    if(req.method()==="GET") return r.fulfill({json:state});
    const cmd=req.postDataJSON();
    calls.push(cmd);
    if(cmd.op==="settings") state.settings=cmd.settings;
    if(cmd.op==="task") {
      state.tasks.push({...cmd,id:"created",development:cmd.stage,checks:cmd.checks.map(name=>({name,verdict:"pending"}))});
      return r.fulfill({json:{taskId:"created"}});
    }
    if(cmd.op==="project" && cmd.project) {
      const id=cmd.projectId||"created";
      const project=state.projects.find(p=>p.id===id)||{id};
      if(!cmd.projectId) state.projects.push(project);
      Object.assign(project,cmd,{name:cmd.project});
      for(const field of cmd.clear) delete project[field];
      return r.fulfill({json:{projectId:id}});
    }
    if(cmd.op==="progress") {
      const task=state.tasks.find(t=>t.id===cmd.taskId);
      task.stage=task.development=cmd.stage;
    }
    return r.fulfill({json:{}});
  });
  const go=async key=>{
    await page.evaluate(key=>window.show(key),key);
    await page.locator("#view-"+key+" .ws-head").waitFor();
  };
  const capture=async name=>{
    await settled(page);
    if(process.env.WS_SCREENSHOTS) await page.screenshot({path:path.join(process.env.WS_SCREENSHOTS,name+".png")});
    const issues=await page.evaluate(()=>[document.documentElement,...document.querySelectorAll(".ws-page:not([hidden]),.ws-page:not([hidden]) .ws-main,dialog[open] .ws-content,.ws-mcp,.ws-mcp pre,.ws-assistants")]
      .filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>[el.id||el.className,el.scrollWidth,el.clientWidth]));
    assert.deepEqual(issues,[],name);
  };
  await page.goto("http://magpie.test/?view=today");
  await page.locator(".ws-plan").waitFor();
  return {page,calls,go,capture,state};
}

async function settled(page) {
  await page.evaluate(()=>Promise.allSettled(document.getAnimations()
    .filter(a=>a.effect.getComputedTiming().iterations!==Infinity).map(a=>a.finished)));
}

async function checkEditor(page,core=false) {
  await settled(page);
  const issues=await page.locator("dialog.ws-editor[open]").evaluate((dialog,core)=>{
    const issues=[];
    const view=dialog.querySelector(".ws-content"), header=dialog.querySelector("header"),footer=dialog.querySelector("footer");
    const d=dialog.getBoundingClientRect(),v=view.getBoundingClientRect(),f=footer.getBoundingClientRect();
    if(d.top<0 || d.bottom>innerHeight || d.left<0 || d.right>innerWidth || d.width>560.5) issues.push("dialog bounds");
    if(header.getBoundingClientRect().bottom>v.top+.5 || v.bottom>f.top+.5 || f.bottom>d.bottom) issues.push("overlap");
    for(const b of footer.querySelectorAll("button")) {
      const r=b.getBoundingClientRect();
      if(r.bottom+2>f.bottom || r.top<f.top || r.left<d.left || r.right>d.right ||
        !b.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2))) issues.push(b.textContent);
    }
    for(const el of [document.documentElement,dialog,view,footer,...dialog.querySelectorAll(".ws-project-fields,.ws-fields,.ws-segments,.ws-path,.ws-tokens")]) {
      if(el.scrollWidth>el.clientWidth+1) issues.push([el.className,el.scrollWidth,el.clientWidth]);
    }
    if(core) {
      const last=view.querySelector(".ws-presets").getBoundingClientRect();
      if(view.scrollTop || last.bottom>v.bottom || view.querySelector(".ws-project-preview").getBoundingClientRect().top<v.top) issues.push("core");
    }
    return issues;
  },core);
  assert.deepEqual(issues,[]);
}

const folderResult={directory:"D:/dev/studio/星河笔记",name:"星河笔记",exists:true,hasGit:true,repo:"https://git.example.org/studio/notes.git"};
async function projectEditor(t,width=1360,dark=false,lang="zh") {
  const ctx=await setup(t,width,lang);
  const {page,go}=ctx;
  await go("projects");
  if(dark) {
    await page.locator(".ws-theme").click();
    await page.waitForFunction(()=>document.documentElement.dataset.theme==="dark" && !document.querySelector("#status").textContent);
  }
  const probes=[];
  await page.route("**/api/workspace/folder",r=>{
    const body=r.request().postDataJSON();
    probes.push(body);
    return r.fulfill({json:folderResult});
  });
  await page.locator("#view-projects [data-ws=newProject]").click();
  const dialog=page.locator("dialog.ws-editor");
  await dialog.waitFor();
  await page.mouse.move(1,1);
  await checkEditor(page,true);
  assert.equal(await dialog.locator("details[open],select").count(),0);
  assert.equal(await dialog.locator(".ws-presets [role=radio]").count(),6);
  return {...ctx,dialog,probes};
}

test("New project light: presets, directory, tokens and complete command",async t=>{
  const {page,capture,dialog,calls,probes}=await projectEditor(t);
  await capture("new-project-light-1360");
  const directory=dialog.locator("[name=directory]"),name=dialog.locator("[name=project]");
  await directory.fill(folderResult.directory);
  await dialog.getByText("已识别 Git 仓库",{exact:true}).waitFor();
  assert.deepEqual(probes,[{choose:false,directory:folderResult.directory}]);
  assert.equal(await name.inputValue(),folderResult.name);
  assert.equal(await dialog.locator("[name=repo]").inputValue(),folderResult.repo);
  assert.match(await dialog.locator(".ws-more summary").innerText(),/已填 1 项/);
  assert.equal(await dialog.locator(".ws-project-preview strong").textContent(),folderResult.name);
  await dialog.locator(".ws-project-preview .ws-git").waitFor();
  await name.fill("实训平台");
  await dialog.getByText("已有同名项目").waitFor();
  await name.fill("星河笔记");
  const radio=name=>dialog.getByRole("radio",{name,exact:true});
  await radio("个人项目").click();
  await radio("个人项目").press("ArrowRight");
  assert.ok(await radio("团队项目").isChecked());
  await radio("团队项目").press("ArrowRight");
  assert.ok(await radio("多环境项目").isChecked());
  await settled(page);
  const more=dialog.locator(".ws-more");
  await more.locator("[name=repo]").waitFor();
  await more.locator("[name=group]").fill("效率工具");
  const tags=dialog.getByRole("textbox",{name:"标签"});
  await tags.fill("客户端");
  await tags.press("Enter");
  assert.equal(calls.length,0);
  assert.equal(await more.locator("[name=tags]").inputValue(),"客户端");
  await tags.fill("协作，协作,草稿,");
  assert.equal(await more.locator("[name=tags]").inputValue(),"客户端,协作,草稿");
  await tags.press("Backspace");
  await more.getByRole("button",{name:"移除 协作"}).click();
  assert.equal(await more.locator("[name=tags]").inputValue(),"客户端");
  await tags.fill("同步");
  await tags.press(",");
  const aliases=dialog.getByRole("textbox",{name:"项目别名"});
  await aliases.fill("Nebula,星河");
  await aliases.press("Enter");
  for(const env of ["dev","test","prod","prod"]) await more.locator("[data-quick="+env+"]").click();
  assert.equal(await more.locator("[name=environments]").inputValue(),"dev,test");
  assert.match(await more.locator("summary").innerText(),/已填 5 项/);
  await page.mouse.move(1,1);
  await checkEditor(page);
  await capture("new-project-expanded-light-1360");
  await dialog.locator(".ws-permissions summary").click();
  await settled(page);
  const row=dialog.getByRole("radiogroup",{name:"记录验证"});
  await row.getByRole("radio",{name:"跟随"}).press("ArrowRight");
  assert.ok(await row.getByRole("radio",{name:"允许"}).isChecked());
  await dialog.locator("[type=submit]").click();
  await page.getByRole("dialog",{name:"项目详情"}).waitFor();
  assert.deepEqual(calls,[{op:"project",project:"星河笔记",directory:folderResult.directory,repo:folderResult.repo,
    group:"效率工具",deliveryTemplate:"multi-env",tags:["客户端","同步"],aliases:["Nebula","星河"],environments:["dev","test"],
    permissions:{verify:"allow"},clear:[]}]);
});

for(const width of [1360,480]) test("New project dark: picker, permissions and footer "+width,async t=>{
  const {page,capture,dialog,probes}=await projectEditor(t,width,true);
  await dialog.getByRole("button",{name:"选择目录"}).click();
  await dialog.getByText("已识别 Git 仓库",{exact:true}).waitFor();
  assert.deepEqual(probes,[{choose:true,directory:""}]);
  await dialog.getByRole("radio",{name:"团队项目"}).click();
  await page.mouse.move(1,1);
  await checkEditor(page,true);
  if(width===480) await capture("new-project-dark-480");
  const permissions=dialog.locator(".ws-permissions");
  const duration=await permissions.evaluate(d=>{
    d.querySelector("summary").click();
    return d.getAnimations()[0]?.effect.getTiming().duration;
  });
  assert.ok(duration>=180 && duration<=240);
  await settled(page);
  assert.equal(await permissions.getByRole("radiogroup").count(),8);
  for(const [label,value] of [["建立任务","允许"],["开发完成","需确认"],["覆盖人工判断","禁止"]]) {
    await permissions.getByRole("radiogroup",{name:label}).getByRole("radio",{name:value}).click();
  }
  assert.match(await permissions.locator("summary").innerText(),/自定义 3 项/);
  await page.mouse.move(1,1);
  await checkEditor(page);
  if(width===1360) await capture("new-project-perms-dark-1360");
  await dialog.locator(".ws-more summary").click();
  await settled(page);
  await dialog.getByRole("textbox",{name:"标签"}).fill("very-long-value".repeat(20)+",");
  await dialog.locator("[name=project]").fill("很长的项目名".repeat(40));
  await checkEditor(page);
  await page.route("**/api/workspace",r=>r.fulfill({status:400,json:{error:"保存失败".repeat(100)}}));
  await dialog.locator("[type=submit]").click();
  await dialog.locator("footer [role=alert]").waitFor();
  await checkEditor(page);
  await dialog.getByRole("button",{name:"取消"}).click();
  await dialog.waitFor({state:"detached"});
});

test("Project directory preserves drafts on cancellation, unsupported picker and stale reads",async t=>{
  const {page,dialog}=await projectEditor(t,480,false,"en");
  const directory=dialog.locator("[name=directory]"),name=dialog.locator("[name=project]");
  const choose=dialog.getByRole("button",{name:"Choose directory"});
  const probe="**/api/workspace/folder";
  await page.route(probe,r=>r.fulfill({json:{unsupported:true}}),{times:1});
  await choose.click();
  await dialog.getByText("Enter the directory path manually").waitFor();
  let old;
  await page.route(probe,r=>{old=r;},{times:1});
  const sent=page.waitForRequest(probe);
  await directory.fill("D:/dev/old");
  await directory.press("Tab");
  await sent;
  await directory.fill(folderResult.directory);
  await dialog.getByText("Git repository detected").waitFor();
  const done=page.waitForResponse(r=>r.url().endsWith("/folder") && r.request().postDataJSON().directory==="D:/dev/old");
  await old.fulfill({json:{...folderResult,name:"Old folder",repo:"stale"}});
  await (await done).finished();
  await dialog.locator(".ws-more summary").click();
  await settled(page);
  const repo=dialog.locator("[name=repo]");
  assert.equal(await name.inputValue(),folderResult.name);
  assert.equal(await repo.inputValue(),folderResult.repo);
  await repo.fill("custom/repo");
  await name.fill("Custom");
  await page.route(probe,r=>r.fulfill({json:{cancelled:true}}),{times:1});
  await choose.click();
  await page.waitForFunction(()=>!document.querySelector(".ws-path button").disabled);
  assert.equal(await directory.inputValue(),folderResult.directory);
  await page.route(probe,r=>r.fulfill({json:{directory:"D:/dev/not-here",name:"not-here",repo:"",exists:false,hasGit:false}}),{times:1});
  await directory.fill("D:/dev/not-here");
  await directory.press("Tab");
  await dialog.getByText("Directory not found").waitFor();
  assert.ok(await dialog.locator(".ws-git").isHidden());
  await choose.click();
  await dialog.getByText("Git repository detected").waitFor();
  assert.equal(await name.inputValue(),"Custom");
  assert.equal(await repo.inputValue(),"custom/repo");
  await checkEditor(page);
});

test("Project save waits for directory defaults and skips motion on request",async t=>{
  const {page,dialog,calls}=await projectEditor(t);
  const more=dialog.locator(".ws-more");
  await page.evaluate(()=>document.body.dataset.wsMotion="rich");
  const reversed=await more.evaluate(async d=>{
    const summary=d.querySelector("summary");
    summary.click();
    const animation=d.getAnimations()[0];
    animation.currentTime=90;
    summary.click();
    await d.getAnimations()[0].finished;
    return [animation.playState,d.open];
  });
  assert.deepEqual(reversed,["idle",false]);
  for(const mode of ["minimal","standard"]) {
    if(mode==="standard") await page.emulateMedia({reducedMotion:"reduce"});
    await page.evaluate(m=>document.body.dataset.wsMotion=m,mode);
    await more.locator("summary").click();
    assert.deepEqual(await more.evaluate(d=>[d.open,d.getAnimations().length]),[true,0]);
    await more.locator("summary").click();
    assert.deepEqual(await more.evaluate(d=>[d.open,d.getAnimations().length]),[false,0]);
  }
  await dialog.locator("[name=directory]").fill(folderResult.directory);
  await dialog.locator("[type=submit]").click();
  await page.getByRole("dialog",{name:"项目详情"}).waitFor();
  assert.deepEqual(calls,[{op:"project",project:folderResult.name,directory:folderResult.directory,repo:folderResult.repo,
    group:"",tags:[],aliases:[],permissions:{},clear:["group"]}]);
});

test("Project settings edit keeps saved fields, MCP and clear semantics",async t=>{
  const {page,go,capture,state,calls}=await setup(t);
  const {status}=await mockMCP(page);
  const p=state.projects[0];
  Object.assign(p,{deliveryTemplate:"team",environments:["dev","test"],aliases:["Training"],tags:["教学","实训"],
    directory:"D:/dev/training-platform",repo:"git.example.org/edu/training-platform",permissions:{query:"allow",manual:"deny",merge:"ask"}});
  await go("projects");
  await page.locator("#view-projects .ws-project[data-id=p0]").click();
  await page.getByRole("tab",{name:"项目设置"}).click();
  const form=page.locator(".ws-project-form"),mcp=page.locator(".ws-mcp");
  await mcp.getByText(status.httpEndpoint,{exact:true}).waitFor();
  await form.locator("[name=repo]").waitFor();
  assert.equal(await form.locator("select").count(),0);
  assert.equal(await form.locator("[name=repo]").inputValue(),p.repo);
  assert.ok(await form.getByRole("radio",{name:"团队项目"}).isChecked());
  assert.equal(await form.locator(".ws-tokens button").count(),5);
  await form.evaluate(el=>el.closest(".ws-content").scrollTop=el.closest(".ws-content").scrollHeight);
  await page.mouse.move(1,1);
  await capture("project-settings-edit-1360");
  await form.locator("[name=project]").fill("实训平台管理端");
  await form.getByRole("radio",{name:"默认流程"}).click();
  await form.getByRole("button",{name:"移除 教学"}).click();
  await form.locator("[name=repo]").fill("");
  await form.locator("[data-quick=test]").click();
  await form.locator(".ws-permissions summary").click();
  await settled(page);
  const query=form.getByRole("radiogroup",{name:"查询任务"});
  assert.ok(await query.getByRole("radio",{name:"允许"}).isChecked());
  await query.getByRole("radio",{name:"跟随"}).click();
  await form.getByRole("button",{name:"保存"}).click();
  await page.locator(".ws-fixed h2").getByText("实训平台管理端").waitFor();
  assert.deepEqual(calls,[{op:"project",projectId:"p0",project:"实训平台管理端",directory:p.directory,group:"教学产品",repo:"",
    tags:["实训"],aliases:["Training"],environments:["dev"],permissions:{manual:"deny",merge:"ask"},clear:["repo","deliveryTemplate"]}]);
  await mcp.getByText(status.httpEndpoint,{exact:true}).waitFor();
  assert.equal(await mcp.getByRole("switch").count(),1);
});

test("New task footer stays in the dialog when the body scrolls",async t=>{
  const {page,go,capture}=await setup(t);
  await go("tasks");
  await page.locator("#view-tasks .ws-head [data-ws=newTask]").click();
  await page.mouse.move(1,1);
  await checkEditor(page);
  await capture("new-task-footer-1360");
  await page.setViewportSize({width:480,height:460});
  const footer=page.locator(".ws-form-footer");
  const start=await footer.boundingBox();
  assert.ok(await page.locator("dialog .ws-content").evaluate(el=>{el.scrollTop=el.scrollHeight;return el.scrollTop>0;}));
  await checkEditor(page);
  assert.deepEqual(await footer.boundingBox(),start);
});

async function darkTheme(page) {
  await page.locator(".ws-theme").click();
  await page.mouse.move(1,1);
  await page.waitForFunction(()=>document.documentElement.dataset.theme==="dark" && !document.querySelector("#status").textContent);
}

async function checkPopup(page,button,up=false) {
  await settled(page);
  assert.equal(await button.getAttribute("aria-expanded"),"true");
  const issues=await button.evaluate((b,up)=>{
    const dialog=b.closest("dialog"),box=dialog.querySelector(".ws-popup");
    const list=document.getElementById(b.getAttribute("aria-controls"));
    const selected=list.querySelector('[aria-selected=true]');
    const r=b.getBoundingClientRect(),p=box.getBoundingClientRect(),s=selected.getBoundingClientRect();
    const issues=[];
    if(!dialog.matches(":modal") || box.closest(".ws-content") || getComputedStyle(box).position!=="fixed") issues.push("layer");
    if(up?p.bottom>r.top:p.top<r.bottom) issues.push("placement");
    if(p.left<0 || p.right>innerWidth || p.top<0 || p.bottom>innerHeight) issues.push("viewport");
    if(!selected.querySelector("svg") || s.top<list.getBoundingClientRect().top-1 || s.bottom>p.bottom) issues.push("selection");
    if(document.activeElement.getAttribute("aria-activedescendant")!==selected.id) issues.push("active option");
    if(new DOMMatrix(getComputedStyle(b.lastElementChild).transform).a>-.99) issues.push("arrow");
    for(const node of [dialog,dialog.querySelector(".ws-content"),box,list,b]) {
      if(node.scrollWidth>node.clientWidth+1) issues.push([node.className,node.scrollWidth,node.clientWidth]);
    }
    for(const y of [p.top+7,p.bottom-7,(s.top+s.bottom)/2]) {
      if(!box.contains(document.elementFromPoint(p.left+p.width/2,y))) issues.push(["occluded",y]);
    }
    return issues;
  },up);
  assert.deepEqual(issues,[]);
}

test("Workspace settings segments save immediately and restore a single tab stop per field",async t=>{
  const {page,go,capture,state}=await setup(t);
  const {status}=await mockMCP(page);
  state.settings.enabled=true;
  await go("tasks");
  const dialog=page.locator(".ws-editor");
  const open=async()=>{
    await page.evaluate(()=>window.workspaceAction("settings"));
    await dialog.getByText(status.httpEndpoint,{exact:true}).waitFor();
    assert.equal(await dialog.locator("select").count(),0);
  };
  await open();
  const motion=dialog.getByRole("radiogroup",{name:"动效强度"});
  const density=dialog.getByRole("radiogroup",{name:"信息密度"});
  async function assertChoice(group,name,value) {
    assert.deepEqual(await group.evaluate((g,name)=>{
      const buttons=[...g.querySelectorAll('[role=radio][tabindex="0"]')];
      const stored=localStorage["bw."+name];
      return [buttons.length,buttons[0].ariaChecked,buttons[0].dataset.id,
        new FormData(g.closest("form")).get(name),name==="motion"?document.body.dataset.wsMotion:document.body.dataset.wsDensity,
        name==="motion"?stored:JSON.parse(stored)];
    },name),[1,"true",value,value,value,value]);
  }
  await motion.getByRole("radio",{name:"精致"}).click();
  await assertChoice(motion,"motion","rich");
  await page.keyboard.press("ArrowRight");
  await assertChoice(motion,"motion","standard");
  await page.keyboard.press("ArrowLeft");
  await assertChoice(motion,"motion","rich");
  await density.getByRole("radio",{name:"紧凑"}).click();
  await assertChoice(density,"density","compact");
  await page.keyboard.press("ArrowLeft");
  await assertChoice(density,"density","roomy");
  await page.keyboard.press("Space");
  await page.keyboard.press("Enter");
  await dialog.locator("header").click();
  await capture("settings-segments-light-1360");
  await page.reload();
  await page.locator(".ws-page:visible .ws-head").waitFor();
  await darkTheme(page);
  await open();
  await assertChoice(motion,"motion","rich");
  await assertChoice(density,"density","roomy");
  await capture("settings-segments-dark-1360");
  await page.setViewportSize({width:480,height:760});
  await checkEditor(page);
  for(const mode of ["minimal","standard"]) {
    if(mode==="standard") await page.emulateMedia({reducedMotion:"reduce"});
    await motion.locator('[data-id='+mode+']').click();
    assert.equal(await density.evaluate(g=>{
      g.querySelector('[data-id=compact]').click();
      const count=g.getAnimations({subtree:true}).length;
      g.querySelector('[data-id=normal]').click();
      return count;
    }),0);
  }
});

test("Workspace task listboxes toggle, flip, filter, dismiss in layers and submit the selected values",async t=>{
  const {page,go,capture,state,calls}=await setup(t);
  const templates=["页面回归","接口联调","账号权限","文件导出","性能检查","异常处理","数据迁移","兼容性","部署检查","交付验收","移动端回归"];
  state.settings.templates=Object.fromEntries(templates.map(k=>[k,[k+"检查","记录结果"]]));
  await go("tasks");
  const open=page.locator("#view-tasks .ws-head [data-ws=newTask]");
  const dialog=page.locator("dialog.ws-editor");
  const project=dialog.getByRole("button",{name:"所属项目"}),stage=dialog.getByRole("button",{name:"开发阶段"});
  const template=dialog.getByRole("button",{name:"验证模板"}),list=dialog.getByRole("listbox");
  await open.click();
  assert.equal(await dialog.locator("select").count(),0);
  for(const trigger of [project,stage,template]) {
    await trigger.click();
    await checkPopup(page,trigger,trigger===template);
    await trigger.click();
    assert.equal(await list.count(),0);
    assert.equal(await trigger.getAttribute("aria-expanded"),"false");
  }
  await project.click();
  await dialog.locator("header").click();
  assert.equal(await list.count(),0);
  await stage.click();
  await page.mouse.click(4,4);
  assert.equal(await list.count(),0);
  assert.ok(await dialog.isVisible());
  await template.click();
  await dialog.evaluate(el=>el.requestClose());
  assert.ok(await template.evaluate(b=>b===document.activeElement));
  await project.press("ArrowDown");
  await page.keyboard.press("Escape");
  assert.equal(await list.count(),0);
  assert.ok(await project.evaluate(b=>b===document.activeElement));
  await page.keyboard.press("Escape");
  await dialog.waitFor({state:"detached"});

  await open.click();
  await dialog.locator("form").evaluate(f=>{
    const input=f.elements.projectId;
    f.changes=[];
    for(const node of [input,input.closest("ws-select"),f]) {
      node.addEventListener("change",e=>f.changes.push([node.tagName,e.target.value]));
    }
  });
  await project.click();
  await list.getByRole("option",{name:"教学工作站"}).click();
  assert.deepEqual(await dialog.locator("form").evaluate(f=>f.changes),[["INPUT","p1"],["WS-SELECT","p1"],["FORM","p1"]]);
  await dialog.locator("[name=title]").fill("核对课程导出结果");
  await dialog.locator("[name=feature]").fill("文档导出");
  await stage.click();
  await list.getByRole("option",{name:"开发中"}).click();
  await stage.click();
  await checkPopup(page,stage);
  await capture("new-task-select-open-light-1360");
  await list.getByRole("option",{name:"已阻塞"}).click();
  const summary=dialog.locator("[name=summary]");
  assert.equal(await summary.evaluate(el=>el.validity.valueMissing),true);
  await stage.press("Enter");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Enter");
  assert.equal(await summary.evaluate(el=>el.required),false);
  await summary.fill("已核对字段顺序与换行");
  await template.click();
  const search=dialog.getByRole("combobox");
  assert.ok(await search.evaluate(el=>document.activeElement===el));
  await search.fill("无此模板");
  assert.equal(await list.getByRole("option").count(),0);
  await search.press("Enter");
  assert.equal(calls.length,0);
  await search.fill("回归");
  assert.equal(await list.getByRole("option").count(),2);
  await search.press("ArrowDown");
  await search.press("ArrowUp");
  await search.press("ArrowDown");
  await search.press("Enter");
  assert.equal(await dialog.locator("[name=checks]").inputValue(),"移动端回归检查, 记录结果");
  await template.click();
  await checkPopup(page,template,true);
  assert.ok(await list.evaluate(el=>el.scrollTop>0));
  await page.keyboard.press("Escape");
  assert.ok(await template.evaluate(b=>b===document.activeElement));
  assert.deepEqual(await dialog.locator("form").evaluate(f=>[...new FormData(f)].filter(([key])=>
    ["projectId","stage","template"].includes(key))),[["projectId","p1"],["stage","developed"],["template","移动端回归"]]);
  await dialog.getByRole("button",{name:"保存"}).click();
  await page.locator(".ws-drawer .ws-fixed h2").getByText("核对课程导出结果").waitFor();
  assert.deepEqual(calls,[{op:"task",projectId:"p1",title:"核对课程导出结果",stage:"developed",feature:"文档导出",
    planDate:dateKey(),dueDate:"",summary:"已核对字段顺序与换行",next:"",checks:["移动端回归检查","记录结果"],clear:["next","dueDate"]}]);
  await page.locator(".ws-drawer [data-ws=edit]").click();
  assert.equal(await dialog.locator("select").count(),0);
  assert.equal(await stage.innerText(),"开发完成");
  await stage.click();
  await page.setViewportSize({width:480,height:460});
  await list.waitFor({state:"detached"});
  await stage.click();
  await checkPopup(page,stage);
  assert.ok(await list.evaluate(el=>el.getBoundingClientRect().bottom>
    el.closest("dialog").querySelector(".ws-content").getBoundingClientRect().bottom));
  await dialog.locator(".ws-content").evaluate(el=>el.scrollTop=el.scrollHeight);
  await list.waitFor({state:"detached"});
  await checkEditor(page);
});

test("Workspace template combobox opens above the field in dark mode",async t=>{
  const {page,go,capture,state}=await setup(t);
  state.settings.templates=Object.fromEntries(["页面回归","接口联调","账号权限","文档导出","性能检查","异常处理","数据迁移","兼容性","部署检查"].map(k=>[k,["核对格式","抽查内容"]]));
  await go("tasks");
  await darkTheme(page);
  await page.locator("#view-tasks .ws-head [data-ws=newTask]").click();
  const dialog=page.locator("dialog.ws-editor"),trigger=dialog.getByRole("button",{name:"验证模板"});
  await dialog.locator("[name=title]").fill("核对课程导出结果");
  await trigger.click();
  await dialog.getByRole("option",{name:"文档导出"}).click();
  await trigger.click();
  await checkPopup(page,trigger,true);
  await capture("new-task-select-flip-dark-1360");
  await page.keyboard.press("Escape");
  for(const [mode,os] of [["rich","no-preference"],["minimal","no-preference"],["standard","reduce"]]) {
    await page.emulateMedia({reducedMotion:os});
    const animated=await trigger.evaluate((b,mode)=>{
      document.body.dataset.wsMotion=mode;
      b.click();
      const animations=b.closest("dialog").querySelector(".ws-popup").getAnimations();
      return [animations.map(a=>a.effect.getTiming().duration),getComputedStyle(b.lastElementChild).transitionDuration];
    },mode);
    if(mode==="rich") {
      assert.ok(animated[0][0]>=160 && animated[0][0]<=200);
      assert.notEqual(animated[1],"0s");
    } else assert.deepEqual(animated,[[],"0s"]);
    await page.keyboard.press("Escape");
  }
});

test("Workspace verification segments respect the check, waiver and evidence rules",async t=>{
  const {page,go,capture,calls,state}=await setup(t);
  const dialog=page.locator(".ws-editor"),group=dialog.getByRole("radiogroup",{name:"验证结果"});
  const check=dialog.locator("[name=check]"),evidence=dialog.locator("[name=evidence]");
  const radio=name=>group.getByRole("radio",{name,exact:true});
  await page.locator("#view-today .ws-task[data-item=t0]").hover();
  await settled(page);
  await page.locator("#view-today [data-ws=verify][data-id=t0]").click();
  assert.equal(await dialog.locator("select").count(),0);
  assert.equal(await group.getByRole("radio").count(),5);
  assert.ok(await radio("需复验").isDisabled());
  await check.fill("评分详情与日志入口");
  await radio("未通过").click();
  await page.keyboard.press("ArrowRight");
  assert.ok(await radio("跳过").isChecked());
  assert.ok(await check.isDisabled());
  assert.equal(await evidence.evaluate(el=>el.validity.valueMissing),true);
  await dialog.locator("[type=submit]").click();
  assert.equal(calls.length,0);
  await radio("通过").press("Space");
  assert.ok(await check.isEnabled());
  assert.equal(await evidence.evaluate(el=>el.required),false);
  await evidence.fill("评分结果显示正常，可从详情打开调用日志。");
  await dialog.locator("header").click();
  await capture("verify-segments-light-1360");
  await page.setViewportSize({width:480,height:760});
  await checkEditor(page);
  await dialog.locator("[type=submit]").click();
  await dialog.waitFor({state:"detached"});
  assert.deepEqual(calls,[{op:"verify",taskId:"t0",check:"评分详情与日志入口",verdict:"pass",evidence:"评分结果显示正常，可从详情打开调用日志。"}]);
  state.tasks[0].checks=[{name:"评分详情",verdict:"pass"}];
  await go("tasks");
  await page.locator("#view-tasks .ws-open[data-id=t0]").click();
  await page.getByRole("tab",{name:"验证成果"}).click();
  await page.locator(".ws-check[data-ws=check]").click();
  assert.ok(await radio("跳过").isDisabled());
  assert.ok(await radio("待验证").isDisabled());
  await radio("需复验").press("Enter");
  assert.equal(await dialog.locator("[name=verdict]").inputValue(),"recheck");
  await checkEditor(page);
});

test("Workspace delivery listboxes link the repo and environment without overflow at 480px",async t=>{
  const {page,go,calls,capture,state}=await setup(t,480);
  state.tasks[8].title="长期任务"+"Workspace".repeat(18);
  await go("delivery");
  await darkTheme(page);
  await page.locator("#view-delivery .ws-head [data-ws=newDelivery]").click();
  const dialog=page.locator(".ws-editor"),task=dialog.getByRole("button",{name:"主任务"});
  const status=dialog.getByRole("button",{name:"交付状态"}),env=dialog.locator("[name=environment]");
  assert.equal(await dialog.locator("select").count(),0);
  await task.click();
  await checkPopup(page,task);
  const search=dialog.getByRole("combobox");
  await search.fill("workspace");
  await search.press("Enter");
  await checkEditor(page);
  assert.equal(await dialog.locator("[name=repo]").inputValue(),"studio-2");
  await task.click();
  await dialog.getByRole("option",{name:/对齐项目导出格式/}).click();
  assert.equal(await dialog.locator("[name=repo]").inputValue(),"studio-1");
  await status.click();
  assert.equal(await search.count(),0);
  await dialog.getByRole("option",{name:"已部署"}).click();
  assert.equal(await env.evaluate(el=>el.validity.valueMissing),true);
  await dialog.locator("[type=submit]").click();
  assert.equal(calls.length,0);
  await status.click();
  await dialog.getByRole("option",{name:"已合并"}).click();
  assert.equal(await env.evaluate(el=>el.required),false);
  await dialog.locator("[name=branch]").fill("feat/course-export");
  await status.click();
  await checkPopup(page,status);
  await capture("delivery-select-dark-480");
  await dialog.getByRole("option",{name:"已部署"}).click();
  await env.fill("dev");
  await dialog.locator("[type=submit]").click();
  await dialog.waitFor({state:"detached"});
  assert.deepEqual(calls,[{op:"delivery",taskId:"t2",repo:"studio-1",deliveryStatus:"deployed",branch:"feat/course-export",
    commit:"",environment:"dev",mr:"",version:"",summary:""}]);
});

test("Workspace delivery cannot submit without an eligible main task",async t=>{
  const {page,go,calls,state}=await setup(t);
  for(const task of state.tasks) task.stage="cancelled";
  await go("delivery");
  await page.locator("#view-delivery .ws-head [data-ws=newDelivery]").click();
  const dialog=page.locator(".ws-editor");
  await dialog.locator("[name=repo]").fill("studio");
  assert.equal(await dialog.locator("form").evaluate(f=>f.checkValidity()),false);
  await dialog.locator("[type=submit]").click();
  assert.equal(calls.length,0);
  assert.ok(await dialog.isVisible());
});


for(const width of [1360,480]) test("Workspace layout "+width,async t=>{
  const {page,go,capture}=await setup(t,width);
  for(const theme of ["light","dark"]) {
    if(theme==="dark") {
      await page.locator(".ws-theme").click();
      await page.mouse.move(1,1);
      await page.waitForFunction(()=>document.documentElement.dataset.theme==="dark" && !document.querySelector("#status").textContent);
    }
    for(const key of ["today","tasks","projects","delivery","records"]) {
      if(key!=="today" || theme!=="light") await go(key);
      if(key==="today") {
        await page.locator(".ws-bot canvas").waitFor();
        await page.waitForFunction(()=>{
          const canvas=document.querySelector(".ws-bot canvas");
          if(!canvas?.width || !canvas.height || getComputedStyle(canvas).opacity!=="1") return false;
          const copy=document.createElement("canvas");
          const ctx=copy.getContext("2d");
          ctx.drawImage(canvas,0,0,48,48);
          return ctx.getImageData(0,0,48,48).data.some(n=>n);
        });
      }
      if(key==="projects") {
        await page.locator(".ws-project .ws-folder").first().waitFor();
        await capture(width+theme+"list");
        await page.locator("#view-projects [data-id=card]").click();
      }
      if(key==="delivery") {
        await page.locator(".ws-shipment[data-remember=t4]:not([open])>summary").click();
        const failure=page.locator(".ws-shipment[open] .ws-error").first();
        if(!await failure.evaluate(d=>d.open)) await failure.locator("summary").click();
      }
      if(key==="records" && !await page.locator(".wr-panel").isVisible()) await page.locator("[data-wr=compose]").click();
      if(key==="records") await page.locator(".wr-paper").waitFor();
      await capture(width+theme+key);
      if(key==="projects") await page.locator("#view-projects [data-id=list]").click();
      if(key==="delivery") await page.locator(".ws-shipment[data-remember=t4]>summary").click();
    }
  }
});

test("Rail, fluid tooltip, project morph and four project tabs",async t=>{
  const {page,go,capture,calls}=await setup(t);
  await page.locator("#sideToggle").click();
  await page.locator("body.ws-rail").waitFor();
  const tip=page.locator(".ws-tooltip.shown");
  await page.locator("#nav [data-view=today]").hover();
  await tip.waitFor();
  const original=await tip.elementHandle();
  assert.equal(await tip.textContent(),"今日工作台");
  await page.locator("#nav [data-view=tasks]").focus();
  assert.equal(await tip.textContent(),"任务管理");
  assert.ok(await tip.evaluate((el,original)=>el===original,original));
  await capture("rail");
  await page.locator("#sideToggle").click();
  await page.locator("body:not(.ws-rail)").waitFor();
  await go("projects");
  const root=page.locator("#view-projects");
  assert.equal(await root.locator(".ws-project .ws-folder i").count(),12);
  await root.getByRole("radio",{name:"卡片"}).click();
  const project=root.locator(".ws-grid .ws-project").first();
  await project.hover();
  await capture("folder");
  await project.click();
  const tabs=page.getByRole("tablist").filter({hasText:"功能进度"});
  assert.equal(await tabs.getByRole("tab").count(),4);
  await page.locator(".ws-feature").first().waitFor();
  await capture("features");
  await tabs.getByText("工作记录").click();
  await page.locator("dialog .ws-timeline article").first().waitFor();
  await tabs.getByText("交付情况").click();
  await page.locator("dialog .ws-shipment").waitFor();
  await page.route("**/api/workspace/sync",r=>r.fulfill({json:{synced:1,updated:1}}));
  const sync=page.waitForRequest("**/api/workspace/sync");
  await page.locator("dialog [data-ws=sync]").click();
  assert.deepEqual((await sync).postDataJSON(),{projectId:"p0"});
  await page.locator("dialog .ws-activity[data-state=done]").waitFor();
  await tabs.getByText("项目设置").click();
  await page.getByRole("radio",{name:"多环境项目"}).click();
  await page.getByRole("textbox",{name:"部署环境"}).fill("dev, test, prod");
  await capture("project-settings");
  await page.locator(".ws-project-form .ws-permissions summary").click();
  await page.getByRole("radiogroup",{name:"查询任务"}).getByRole("radio",{name:"需确认"}).click();
  await page.locator(".ws-project-form [type=submit]").click();
  assert.equal(calls[0].permissions.query,"ask");
  assert.equal(calls[0].deliveryTemplate,"multi-env");
  assert.deepEqual(calls[0].environments,["dev","test","prod"]);
});

test("Workspace filter chips toggle, switch, dismiss and restore focus",async t=>{
  const {page,go,capture}=await setup(t);
  const menu=page.locator(".ws-options");
  async function check(chip,open) {
    assert.equal(await menu.count(),Number(open));
    assert.equal(await menu.isVisible(),open);
    assert.equal(await chip.getAttribute("aria-expanded"),String(open));
    assert.equal(await chip.evaluate(el=>el.classList.contains("open")),open);
  }
  await go("tasks");
  const tasks=page.locator("#view-tasks");
  const feature=tasks.getByRole("button",{name:"全部功能"});
  const project=tasks.getByRole("button",{name:"全部项目"});
  const stage=tasks.getByRole("button",{name:"全部阶段"});
  for(const chip of [feature,project,stage,tasks.getByRole("button",{name:"全部时间"})]) {
    await chip.click();
    if(chip===feature) await capture("filters-open");
    await check(chip,true);
    await chip.click();
    await check(chip,false);
    if(chip===feature) await capture("filters-closed");
  }
  await project.click();
  await check(project,true);
  await stage.click();
  await check(stage,true);
  assert.equal(await project.getAttribute("aria-expanded"),"false");
  assert.equal(await tasks.locator(".ws-chip.open").count(),1);
  await tasks.locator("h1").click();
  await check(stage,false);
  await feature.press("ArrowUp");
  await check(feature,true);
  await page.keyboard.press("Escape");
  await check(feature,false);
  assert.ok(await feature.evaluate(el=>el===document.activeElement));
  await feature.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  const selected=await menu.locator(".pm-item:focus").textContent();
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await check(feature,false);
  assert.ok(await feature.evaluate(el=>el===document.activeElement));
  assert.equal(await feature.innerText(),selected.trim());
  for(const key of ["delivery","records"]) {
    await go(key);
    const root=page.locator("#view-"+key);
    if(key==="records") await root.locator("[data-wr=extra]").click();
    const chips=root.locator(".ws-chip[data-pick]");
    assert.ok(await chips.count()>0);
    for(const chip of await chips.all()) {
      await check(chip,false);
      await chip.click();
      await check(chip,true);
      await chip.click();
      await check(chip,false);
    }
  }
});

test("Keyboard filters, dual meters, stage correction, upload and focus restoration",async t=>{
  const {page,go,capture,calls}=await setup(t);
  await go("tasks");
  const root=page.locator("#view-tasks");
  await root.getByRole("radio",{name:"全部",exact:true}).press("ArrowRight");
  assert.equal(await root.locator(".ws-task").count(),3);
  assert.equal(await root.locator(".ws-task .ws-meter").count(),6);
  await root.getByRole("radio",{name:"已阻塞"}).click();
  assert.equal(await root.locator(".ws-task").count(),1);
  await root.getByRole("radio",{name:"全部",exact:true}).click();
  await root.locator("[data-pick=projectId]").click();
  await page.locator(".ws-options .pm-item").filter({hasText:"实训平台"}).click();
  await root.locator(".ws-query input").fill("评分");
  assert.equal(await root.locator(".ws-task").count(),1);
  const trigger=root.locator(".ws-open").first();
  await trigger.click();
  await page.locator(".ws-picker summary").click();
  assert.equal(await page.locator(".ws-picker [data-id=completed]").count(),0);
  await capture("stage");
  await page.locator(".ws-picker [data-id=analysis]").click();
  await page.locator(".ws-picker summary").filter({hasText:"分析中"}).waitFor();
  await page.locator(".ws-picker summary").click();
  await page.locator(".ws-picker [data-id=blocked]").click();
  await page.locator("dialog [name=summary]").fill("等待联调");
  await page.locator("dialog [type=submit]").click();
  await page.locator(".ws-picker summary").filter({hasText:"已阻塞"}).waitFor();
  assert.deepEqual(calls[1],{op:"progress",taskId:"t0",stage:"blocked",summary:"等待联调"});
  assert.deepEqual(calls[0],{op:"progress",taskId:"t0",stage:"analysis"});
  await page.locator("dialog [data-ws=verify]").click();
  await page.locator(".ws-upload input").setInputFiles({name:"shot.png",mimeType:"image/png",buffer:await page.screenshot()});
  await page.locator(".ws-upload img").waitFor();
  await page.locator(".ws-upload button").click();
  assert.equal(await page.locator(".ws-upload input").inputValue(),"");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await page.locator("dialog[open]").waitFor({state:"detached"});
  assert.ok(await trigger.evaluate(el=>el===document.activeElement));
  await root.getByRole("radio",{name:"列表"}).click();
  await root.locator(".ws-task:not(.ws-tile)").waitFor();
});

test("Delivery summary, safe links, history, 404 and retry",async t=>{
  const {page,go}=await setup(t);
  const root=page.locator("#view-delivery");
  await go("delivery");
  assert.equal(await root.locator(".ws-shipment:visible").count(),2);
  await root.getByRole("radio",{name:"未推送"}).click();
  assert.equal(await root.locator(".ws-shipment:visible").count(),2);
  await root.getByRole("radio",{name:"异常"}).click();
  assert.equal(await root.locator(".ws-shipment:visible").count(),1);
  const summary=root.locator(".ws-shipment>summary").first();
  assert.match(await summary.innerText(),/3 仓库 · 已推送 2\/3 · 已合并 1\/3/);
  await summary.click();
  assert.equal(await root.locator(".ws-delivery").count(),3);
  assert.equal(await root.locator(".ws-external").first().getAttribute("href"),"https://example.org/mr/0");
  await root.locator(".ws-error summary").click();
  await root.getByText(/单元测试失败/).waitFor();
  await page.route("**/api/workspace/sync",r=>r.fulfill({status:404}));
  await root.locator("[data-ws=sync]").click();
  await page.locator(".ws-activity").filter({hasText:"暂不支持"}).waitFor();
  let release;
  const wait=new Promise(resolve=>{release=resolve;});
  await page.route("**/api/workspace/sync",async r=>{
    assert.equal(r.request().method(),"POST");
    assert.deepEqual(r.request().postDataJSON(),{});
    await wait;
    await r.fulfill({json:{synced:3,updated:2,warnings:[],syncedAt:new Date().toISOString()}});
  });
  await page.locator(".ws-activity button").click();
  await page.locator(".ws-activity[data-state=busy] canvas").waitFor();
  release();
  await page.locator(".ws-activity[data-state=done]").filter({hasText:"已更新 2 / 3"}).waitFor();
  await page.locator(".ws-activity[data-state=idle]").waitFor({state:"attached"});
  assert.equal(await page.locator(".ws-activity").isVisible(),false);
  await root.locator(".ws-shipment[open]").waitFor();
  await root.getByRole("radio",{name:"全部",exact:true}).click();
  await root.locator(".ws-done summary").first().click();
  await root.locator(".ws-done .ws-shipment").waitFor();
});

function mockMCP(page) {
  const status={
    enabled:true,hubEnabled:false,serverName:"better-workspace",
    httpEndpoint:"http://127.0.0.1:4567/mcp/magpie/workspace",
    stdioCommand:"D:\\Program Files\\Better Workspace\\"+"local-development-".repeat(5)+"\\workspace.exe",
    stdioArgs:["mcp","workspace"],instructionSnippet:"用 workspace_track 查询任务，复用 taskId。",
    agents:["Codex","Claude Code","Cursor","Antigravity"].map((name,i)=>({
      id:["codex","claude","cursor","agy"][i],name,installed:true,mcpConnected:i===0,instructionSynced:i===0,
    })),
  };
  const copies=[],requests=[];
  return Promise.all([
    page.route("**/api/copy",r=>{
      copies.push(r.request().postDataJSON().text);
      return r.fulfill({json:{}});
    }),
    page.route("**/api/workspace/mcp-*",r=>{
      const req=r.request();
      if(req.method()==="GET") return r.fulfill({json:status});
      const body=req.postDataJSON();
      requests.push([req.url().split("/").pop(),body]);
      if(req.url().endsWith("selftest")) return r.fulfill({json:{ok:false,steps:[
        {name:"initialize",ok:true,detail:"ready"},{name:"query",ok:false,detail:"offline"},
      ]}});
      return r.fulfill({json:{...status,hubEnabled:true,instructionApplied:true,
        agents:status.agents.map(a=>({...a,mcpConnected:body.agents.includes(a.id),instructionSynced:body.agents.includes(a.id)}))}});
    }),
  ]).then(()=>({status,copies,requests}));
}

for(const width of [1360,480]) test("MCP setup from project, tasks and settings "+width,async t=>{
  const {page,go,capture,state,calls}=await setup(t,width);
  const {status,copies,requests}=await mockMCP(page);
  const project=state.projects[0];
  const panel=page.locator("dialog .ws-mcp");
  const open=async key=>{
    await go(key);
    await page.locator("#view-"+key+" .ws-head").getByRole("button",{name:"MCP 接入"}).click();
    await page.getByRole("dialog",{name:"AI 接入与 MCP 配置"}).waitFor();
    await panel.getByText(status.httpEndpoint,{exact:true}).waitFor();
  };
  const copy=async name=>{
    const b=panel.getByRole("button",{name,exact:true});
    const count=copies.length;
    await b.click();
    await panel.locator(name==="复制地址"?"[data-mcp=url]":"[data-mcp=copy]").filter({hasText:"已复制"}).waitFor();
    assert.equal(copies.length,count+1);
    return copies.at(-1);
  };
  const tab=name=>panel.getByRole("tab",{name});
  await open("projects");
  assert.equal(await panel.getByRole("checkbox").count(),4);
  await panel.getByText("MCP Hub 未开启").waitFor();
  await capture("mcp-global-"+width);
  assert.equal(await copy("复制地址"),status.httpEndpoint);
  await tab("AI 接入指令").click();
  assert.equal(await copy("复制指令"),status.instructionSnippet);
  await page.keyboard.press("Escape");
  await open("tasks");
  await capture("mcp-tasks-"+width);
  await page.keyboard.press("Escape");
  assert.deepEqual(requests,[]);
  project.directory="D:/dev/"+"workspace-".repeat(7)+"教学产品";
  state.settings={enabled:true,excludedProjects:["p2"],excludedDirectories:["D:/temp"],permissions:{manual:"deny"},templates:{API:["验证"]}};
  await go("projects");
  for(const theme of ["light","dark"]) {
    if(theme==="dark") {
      await page.locator(".ws-theme").click();
      await page.waitForFunction(()=>document.documentElement.dataset.theme==="dark" && !document.querySelector("#status").textContent);
    }
    await page.locator("#view-projects .ws-project[data-id=p0]").click();
    await page.getByRole("tab",{name:"项目设置"}).click();
    await panel.getByText(status.httpEndpoint,{exact:true}).waitFor();
    await panel.getByText(project.directory,{exact:true}).waitFor();
    assert.match(await panel.innerText(),/projectId.*p0/);
    await page.mouse.move(1,1);
    await capture("mcp-project-"+theme+"-"+width);
    assert.equal(await tab("HTTP 配置").getAttribute("aria-selected"),"true");
    assert.deepEqual(JSON.parse(await copy("复制配置")),{mcpServers:{"better-workspace":{type:"http",url:status.httpEndpoint}}});
    await tab("stdio 配置").click();
    assert.deepEqual(JSON.parse(await copy("复制配置")),{mcpServers:{"better-workspace":{command:status.stdioCommand,args:status.stdioArgs}}});
    await panel.locator("pre").scrollIntoViewIfNeeded();
    await capture("mcp-stdio-"+theme+"-"+width);
    await tab("stdio 配置").press("ArrowRight");
    assert.equal(await tab("AI 接入指令").getAttribute("aria-selected"),"true");
    const prompt=await copy("复制项目提示词");
    for(const part of [project.name,project.directory,"projectId","p0","workspace_track","开工","进展","阻塞","验证","交付"]) assert.ok(prompt.includes(part),part);
    await capture("mcp-prompt-"+theme+"-"+width);
    if(theme==="light") await page.keyboard.press("Escape");
  }
  const toggle=panel.getByRole("switch",{name:"允许 AI 通过 MCP 更新本项目任务"});
  assert.ok(await toggle.isChecked());
  const draft=page.locator(".ws-project-form [name=project]");
  await draft.fill("未保存的项目名");
  state.settings.excludedProjects.push("p3");
  const before=structuredClone(state.settings);
  await toggle.click();
  await panel.getByText("已保存",{exact:true}).waitFor();
  assert.deepEqual(calls[0],{op:"settings",settings:{...before,excludedProjects:["p2","p3","p0"]}});
  assert.ok(!await toggle.isChecked());
  assert.equal(await draft.inputValue(),"未保存的项目名");
  await page.route("**/api/workspace",r=>r.request().method()==="POST"?r.fulfill({status:500,json:{error:"save failed"}}):r.fallback(),{times:2});
  await toggle.click();
  await panel.getByText("save failed").waitFor();
  assert.ok(!await toggle.isChecked());
  await toggle.click();
  await panel.getByText("已保存",{exact:true}).waitFor();
  assert.deepEqual(calls[1],{op:"settings",settings:before});
  await panel.getByRole("checkbox",{name:/Claude Code/}).check();
  await panel.getByRole("button",{name:"一键应用 MCP 与共享指令"}).click();
  await panel.getByText("已应用 MCP 与共享指令").waitFor();
  await panel.getByText("MCP Hub 已开启").waitFor();
  assert.match(await panel.locator("label").filter({hasText:"Claude Code"}).innerText(),/已连接.*已同步/s);
  await panel.getByRole("button",{name:"运行连接自测"}).click();
  await panel.getByText("✓ initialize · ready").waitFor();
  await panel.getByText("× query · offline").waitFor();
  await capture("mcp-diagnostics-"+width);
  assert.deepEqual(requests,[["mcp-setup",{agents:["codex","claude"],applyInstructions:true,enableHub:true}],["mcp-selftest",{}]]);
  await page.keyboard.press("Escape");
  await page.locator("#prefs").click();
  await page.getByText("工作管理与 MCP 接入",{exact:true}).waitFor();
  await capture("mcp-settings-"+width);
  await page.locator("#ws-pref").click();
  await panel.getByText(status.httpEndpoint,{exact:true}).waitFor();
  await capture("mcp-preferences-"+width);
});

test("MCP setup keeps global policy, and missing directories have no project prompt",async t=>{
  const {page,go,state,calls,capture}=await setup(t,480,"en");
  const {status,requests}=await mockMCP(page);
  state.projects[0].directory="";
  state.settings={...state.settings,enabled:true,excludedProjects:["p0"],permissions:{update:"ask"}};
  const before=structuredClone(state.settings);
  await go("tasks");
  await page.locator("#view-tasks").getByRole("button",{name:"MCP setup"}).click();
  const panel=page.locator("dialog .ws-mcp");
  await panel.getByText(status.httpEndpoint,{exact:true}).waitFor();
  const toggle=panel.getByRole("switch");
  assert.ok(await toggle.isChecked());
  await toggle.click();
  await panel.getByText("Recording off").waitFor();
  assert.deepEqual(calls,[{op:"settings",settings:{...before,enabled:false}}]);
  assert.ok(!await toggle.isChecked());
  await page.keyboard.press("Escape");
  status.enabled=false;
  status.agents.forEach(a=>a.installed=false);
  await go("projects");
  await page.locator("#view-projects .ws-project[data-id=p0]").click();
  await page.getByRole("tab",{name:"Project settings"}).click();
  await panel.getByText("No installed assistants found").waitFor();
  assert.equal(await panel.getByRole("checkbox").count(),0);
  assert.ok(!await toggle.isChecked());
  await panel.getByRole("tab",{name:"AI instructions"}).click();
  await panel.getByRole("tabpanel").getByText("Enter and save the project directory first").waitFor();
  assert.equal(await panel.getByRole("button",{name:"Copy project prompt"}).count(),0);
  assert.deepEqual(requests,[]);
  await capture("mcp-no-directory");
});

test("Live motion preference, OS override and explicit MCP setup",async t=>{
  const {page,capture}=await setup(t);
  const status={enabled:true,hubEnabled:true,serverName:"workspace",instructionApplied:true,agents:[{id:"codex",name:"Codex",installed:true}]};
  let body;
  await page.route("**/api/workspace/mcp-*",r=>{
    if(r.request().url().endsWith("setup")) body=r.request().postDataJSON();
    return r.fulfill({json:r.request().url().endsWith("selftest")?{ok:true,steps:[{ok:true,name:"Hub",detail:"ready"}]}:status});
  });
  await page.evaluate(()=>window.workspaceAction("settings"));
  for(const v of ["rich","minimal","standard"]) {
    await page.locator(`[data-group=motion] [data-id=${v}]`).click();
    assert.deepEqual(await page.evaluate(()=>[document.body.dataset.wsMotion,localStorage["bw.motion"]]),[v,v]);
    if(v==="minimal") assert.equal(await page.locator(".ws-folder b").first().evaluate(el=>getComputedStyle(el).transitionDuration),"0s");
  }
  await capture("mcp");
  await page.locator(".ws-mcp input").check();
  await page.locator("[data-mcp=setup]").click();
  await page.locator(".ws-mcp").getByText("已应用 MCP 与共享指令").waitFor();
  assert.deepEqual(body,{agents:["codex"],applyInstructions:true,enableHub:true});
  await page.locator("[data-mcp=selftest]").click();
  await page.locator(".ws-mcp").getByText(/Hub · ready/).waitFor();
  await page.keyboard.press("Escape");
  await page.route("**/api/workspace/mcp-status",r=>r.fulfill({status:404}));
  await page.evaluate(()=>window.workspaceAction("settings"));
  await page.locator(".ws-mcp .ws-error").filter({hasText:"暂不支持"}).waitFor();
  await page.keyboard.press("Escape");
  await page.emulateMedia({reducedMotion:"reduce"});
  await page.locator(".ws-recent[data-ws=project]").first().hover();
  assert.equal(await page.locator(".ws-folder b").first().evaluate(el=>getComputedStyle(el).transform),"none");
});

test("Reordering never changes stage, and dividers remember width",async t=>{
  const {page,go,calls}=await setup(t,1360,"en");
  const rows=page.locator(".ws-plan [data-sort] .ws-open");
  const reordered=page.waitForResponse(r=>r.url().endsWith("/api/workspace") && r.request().method()==="POST");
  await rows.first().dragTo(rows.nth(1));
  await reordered;
  assert.deepEqual(calls[0],{op:"reorder",order:["t1","t0","t2"]});
  const drag=async(el,delta)=>{
    const b=await el.boundingBox();
    const x=b.x+b.width/2,y=b.y+100;
    await page.mouse.move(x,y);
    await page.mouse.down();
    await page.mouse.move(x+delta,y,{steps:5});
    await page.mouse.up();
  };
  const edge=page.locator("#sideEdge");
  await drag(edge,35);
  assert.equal(await page.evaluate(()=>localStorage["magpie.sideWidth"]),"251");
  await edge.dblclick();
  assert.equal(await page.evaluate(()=>localStorage["magpie.sideWidth"]),"216");
  await drag(edge,-135);
  await page.locator("body.ws-rail").waitFor();
  await page.locator("#sideToggle").click();
  await page.locator("body:not(.ws-rail)").waitFor();
  await go("records");
  await page.locator("[data-wr=compose]").click();
  const grip=page.locator(".wr-grip");
  await grip.waitFor();
  await drag(grip,50);
  assert.ok(await page.evaluate(()=>Number(localStorage["bw.split"])>46));
});

for(const width of [1360,480]) for(const dirty of [true,false]) test("Fixed workspace navigation "+width+" legacy="+dirty,async t=>{
  const {page,capture}=await setup(t,width,"zh",dirty);
  const tools=page.locator("#ws-tools");
  const check=async(open,active)=>{
    await page.waitForFunction(()=>!document.documentElement.classList.contains("nav-morph") && !navTop.raf);
    const result=await page.evaluate(()=>{
      const rows=[...document.querySelectorAll("#nav > :is(.ws-label,#ws-tools,button[data-view]:not([data-secondary]))")];
      const rect=b=>{const {top,bottom,left,right}=b.getBoundingClientRect();return {top,bottom,left,right};};
      const hl=document.querySelector(".nav-top-hl");
      const on=document.querySelector("#nav button.on");
      return {ids:rows.map(b=>b.dataset.view||b.id||b.className),positions:rows.map(rect),
        selected:on?.dataset.view,button:on&&rect(on),highlight:hl.offsetWidth?rect(hl):null};
    });
    assert.deepEqual(result.ids,["ws-label","today","tasks","projects","delivery","records","ws-tools","agents","providers","usage","library"]);
    const pos=result.positions;
    for(let i=0;i<(open?11:7);i++) {
      assert.ok(pos[i].bottom>pos[i].top && (!i || pos[i].top>pos[i-1].top),JSON.stringify(result));
    }
    for(const b of pos.slice(7)) assert.ok(open?b.top>pos[6].bottom:b.bottom===0,JSON.stringify(result));
    assert.equal(await tools.getAttribute("aria-expanded"),String(open));
    assert.equal(result.selected,active);
    if(!active || !open && active!=="today") assert.equal(result.highlight,null);
    else for(const k of ["top","bottom","left","right"]) assert.ok(Math.abs(result.highlight[k]-result.button[k])<1,JSON.stringify(result));
  };
  await check(false,"today");
  await tools.click();
  await check(true,"today");
  for(const key of ["agents","providers"]) {
    await page.locator('#nav button[data-view='+key+']').click();
    await page.locator("#view-"+key).waitFor();
    await check(true,key);
  }
  await page.mouse.move(width-10,500);
  await page.locator("#sideGw").waitFor();
  assert.ok((await page.locator("#sideGw").boundingBox()).y>(await page.locator("#prefs").boundingBox()).y);
  await page.locator(".ws-tooltip.shown").waitFor({state:"hidden"});
  if(!dirty) await capture("nav-"+width);
  await tools.click();
  await check(false,"providers");
  assert.notEqual(await tools.evaluate(b=>getComputedStyle(b).backgroundColor),"rgba(0, 0, 0, 0)");
  await tools.click();
  await check(true,"providers");
  await page.locator("#sideToggle").click();
  await check(true,"providers");
  if(width===480 && !dirty) await capture("sidebar-expanded-480");
  if(width===480) await page.mouse.click(425,600);
  else await page.locator("#sideToggle").click();
  await page.setViewportSize({width:width===480?1360:480,height:760});
  await check(true,"providers");
  assert.equal(await page.locator("body.ws-rail").count(),width===480?0:1);
  await page.locator("#prefs").click();
  await page.locator("#ws-pref").waitFor();
  assert.equal(await page.locator("#navPagesRow").isVisible(),false);
  await page.evaluate(()=>settingsLoad);
  await check(true,undefined);
});

test("Silent refresh tracks visibility, focus and the active page without replacing unchanged rows",async t=>{
  const {page,state,capture}=await setup(t);
  const focus=()=>page.evaluate(()=>window.dispatchEvent(new Event("focus")));
  const settled=()=>page.waitForFunction(()=>!polling.size);
  await page.locator(".ws-theme").waitFor();
  assert.equal(await page.locator("#sync:visible,.ws-activity:visible").count(),0);
  await page.locator("#sideGw[title*='127.0.0.1:3455']").waitFor();
  await capture("idle-top");
  const first=await page.locator(".ws-plan").elementHandle();
  const button=page.locator("#sideToggle");
  await button.focus();
  const read=page.waitForResponse("**/api/workspace");
  await focus();
  await read;
  await settled();
  assert.ok(await first.evaluate(el=>el.isConnected));
  await page.route("**/api/workspace",r=>r.fulfill({status:503,json:{error:"offline"}}),{times:1});
  const failed=page.waitForResponse(r=>r.url().endsWith("/api/workspace") && r.status()===503);
  await focus();
  await failed;
  await settled();
  assert.ok(await first.evaluate(el=>el.isConnected));
  assert.equal(await page.locator(".slot-error:visible,.ws-activity:visible").count(),0);
  state.tasks[0].title="工作台可见后同步";
  await page.evaluate(()=>document.dispatchEvent(new Event("visibilitychange")));
  await page.locator(".ws-plan").getByText(state.tasks[0].title).waitFor();
  assert.ok(await button.evaluate(el=>el===document.activeElement));
  state.tasks[0].title="工作台定时同步";
  await page.locator(".ws-plan").getByText(state.tasks[0].title).waitFor({timeout:9500});
  await page.locator("#ws-tools").click();
  await page.locator("#nav [data-view=agents]").click();
  await page.locator("#agents .agent").first().waitFor();
  let name="本机编程助手",count=0;
  await page.route("**/api/state",r=>{
    count++;
    return r.fulfill({json:{agents:[{id:"codex",name,fields:[]}],profiles:[],settings:{lang:"zh",theme:"light"}}});
  });
  await button.focus();
  await focus();
  await page.locator("#agents .agent").getByText(name).waitFor();
  const row=await page.locator("#agents .agent").first().elementHandle();
  await focus();
  await settled();
  assert.ok(await row.evaluate(el=>el.isConnected));
  const before=count;
  await page.evaluate(()=>{
    document.dispatchEvent(new Event("dragstart",{bubbles:true}));
    document.dispatchEvent(new Event("pointercancel",{bubbles:true}));
  });
  await focus();
  await page.evaluate(()=>document.dispatchEvent(new Event("dragend",{bubbles:true})));
  assert.equal(count,before);
  name="编程助手定时同步";
  await page.locator("#agents .agent").getByText(name).waitFor({timeout:18000});
  assert.ok(await button.evaluate(el=>el===document.activeElement));
  await page.locator("#nav [data-view=providers]").click();
  const search=page.locator("#addSheet input:visible").first();
  await search.fill("Test");
  let reads=0;
  await page.route("**/api/providers",r=>{
    reads++;
    return r.fulfill({json:{providers:[{id:"custom",name:"同步的供应商",host:"api.example.com",models:[],agents:[],key:{set:false}}],presets:[],plugins:[],excluded:[]}});
  });
  await focus();
  await settled();
  assert.equal(reads,0);
  assert.ok(await search.evaluate(el=>el===document.activeElement && el.value==="Test"));
  await button.focus();
  await focus();
  await page.locator("#providers").getByText("同步的供应商").first().waitFor();
  const provider=await page.locator("#providers").getByText("同步的供应商").first().elementHandle();
  await focus();
  await settled();
  assert.ok(await provider.evaluate(el=>el.isConnected));
  for(const [key,selector,api] of [["library",".lib-body","**/api/library"],["usage",".subscription-card","**/api/usage?*"]]) {
    await page.locator("#nav button[data-view="+key+"]").click();
    await page.locator("#view-"+key+" "+selector).first().waitFor();
    await button.focus();
    const response=page.waitForResponse(api);
    await focus();
    await response;
    await settled();
    assert.ok(await button.evaluate(el=>el===document.activeElement));
  }
  assert.equal(await page.locator("#sync:visible,.ws-activity:visible").count(),0);
});

for(const width of [1360,480]) test("Settings keep the installed version without Magpie update prompts "+width,async t=>{
  const {page,capture}=await setup(t,width);
  const requests=[];
  await page.route(/\/api\/(update|whatsnew)([/?]|$)/,r=>{
    requests.push(r.request().url());
    return r.fulfill({json:{current:"1.0.1",latest:"2.0.0",state:"ready",show:true}});
  });
  await page.route("**/api/settings",r=>r.fulfill({json:{lang:"zh",theme:"light",version:"1.0.1",dir:"C:/Users/demo/.better-workspace",gateway:"http://127.0.0.1:3455",updateHookShow:true,updateMirror:"https://mirror.invalid",proxySource:"none"}}));
  await page.goto("http://magpie.test/?view=settings&tab=general&ask=update");
  await page.locator("#ws-pref").waitFor();
  await page.evaluate(()=>settingsLoad);
  assert.equal(await page.locator("#navPagesRow:visible,#sync,#update,#updateHide,.update-wrap,#updateProxyRow").count(),0);
  const tab=page.locator("#setTab-about:visible,.nav-s[data-of=setTab-about]:visible").first();
  await tab.click();
  if(width===480) assert.ok((await tab.boundingBox()).y>=(await page.locator(".top").boundingBox()).height);
  await page.locator("#about code").getByText("1.0.1",{exact:true}).waitFor();
  assert.equal(await page.locator("#updateSourceRow,.update-auto-row,.update-mirror-row,.update-hook-fold,.whatsnew-row").count(),0);
  assert.doesNotMatch(await page.locator("#view-settings").textContent(),/检查更新|下载源|更新镜像|跳过此版本|mirror\.invalid|usemagpie\.ai/);
  assert.deepEqual(requests,[]);
  await page.mouse.move(width-5,500);
  await page.locator("#sideGw[title*='127.0.0.1:3455']").waitFor();
  await capture("about-"+width);
});

const magpiePreview={
  found:true,sourceDir:"C:/Users/demo/.config/magpie",total:3,importable:2,duplicate:1,
  items:[
    {id:"studio",name:"开发工作室",preset:"OpenAI",baseUrl:"https://api.example.com/v1",keyMasked:"sk-1…e72a",modelsCount:4,status:"new"},
    {id:"deepseek",name:"DeepSeek",preset:"DeepSeek",baseUrl:"https://api.deepseek.com",keyMasked:"sk-9…ab12",modelsCount:2,status:"duplicate"},
    {id:"local",name:"本地模型",preset:"Ollama",baseUrl:"http://127.0.0.1:11434",keyMasked:"",modelsCount:1,status:"conflict"},
  ],
};

for(const width of [1360,480]) test("Magpie import preview and confirmation "+width,async t=>{
  const {page,capture}=await setup(t,width);
  const posts=[];
  let unblock;
  const pending=new Promise(resolve=>{unblock=resolve;});
  await page.route("**/api/import-magpie/preview",r=>{
    assert.equal(r.request().method(),"GET");
    return r.fulfill({json:magpiePreview});
  });
  await page.route("**/api/import-magpie",async r=>{
    posts.push([r.request().method(),r.request().postDataJSON()]);
    await pending;
    await r.fulfill({json:{imported:2,skipped:1,sourceDir:magpiePreview.sourceDir,names:["开发工作室","本地模型"]}});
  });
  await page.route("**/api/providers*",r=>r.fulfill({json:{
    providers:posts.length?magpiePreview.items.filter(i=>i.status!=="duplicate").map(i=>({id:i.id,name:i.name,host:new URL(i.baseUrl).host,ready:true,key:{set:!!i.keyMasked,masked:i.keyMasked},models:Array.from({length:i.modelsCount},(_,n)=>({id:"m"+n,on:true})),agents:[]})):[],
    plugins:[],presets:[],excluded:[],gateway:{running:true,url:"http://127.0.0.1:3455",calls:[]},
  }}));
  await page.locator("#ws-tools").click();
  await page.locator("#nav [data-view=providers]").click();
  await page.locator("#view-providers.pv-empty #addSheet").waitFor();
  const entry=page.getByRole("button",{name:"从 Magpie 导入供应商"});
  await entry.click();
  const modal=page.getByRole("dialog",{name:"从 Magpie 导入供应商"});
  const submit=modal.getByRole("button",{name:"一键导入（2 项）"});
  await submit.waitFor();
  assert.deepEqual(posts,[]);
  for(const text of [magpiePreview.sourceDir,"sk-1…e72a","4 个模型","可导入","已存在将跳过","同名将另存"]) {
    assert.ok((await modal.innerText()).includes(text),text);
  }
  assert.equal(await modal.locator(".mi-row").count(),3);
  await page.evaluate(()=>window.dispatchEvent(new Event("focus")));
  await capture("import-"+width);
  await submit.click();
  await modal.getByText("正在导入供应商…").waitFor();
  assert.deepEqual(posts,[["POST",{}]]);
  unblock();
  await modal.waitFor({state:"hidden"});
  await page.locator("#providers .provider").filter({hasText:"开发工作室"}).waitFor();
  await page.locator("#status").filter({hasText:"已从 Magpie 导入 2 个供应商，跳过 1 个重复项"}).waitFor();
  assert.ok(await entry.isVisible());
  assert.doesNotMatch(await page.locator("#providers").innerText(),/undefined/);
  await capture("imported-"+width);
});

test("Magpie import retries preview failures and never writes missing or synced sources",async t=>{
  const {page}=await setup(t,1360,"en");
  let call=0;
  const posts=[];
  await page.route("**/api/import-magpie/preview",r=>{
    if(++call===1) return r.fulfill({status:404});
    if(call===2) return r.abort();
    if(call===3) return r.fulfill({json:{found:false,items:[],importable:0}});
    return r.fulfill({json:{...magpiePreview,importable:0,items:[magpiePreview.items[1]]}});
  });
  await page.route("**/api/import-magpie",r=>{posts.push(r.request().method());return r.abort();});
  await page.evaluate(()=>show("providers"));
  const entry=page.locator("#importMagpie");
  await entry.click();
  const modal=page.locator(".mi-dialog");
  await modal.getByText(/does not support/).waitFor();
  await modal.getByRole("button",{name:"Try again"}).click();
  await modal.getByText(/Could not read/).waitFor();
  await modal.getByRole("button",{name:"Try again"}).click();
  await modal.getByText(/No local Magpie/).waitFor();
  await page.keyboard.press("Escape");
  await modal.waitFor({state:"detached"});
  await entry.click();
  await modal.getByText(/already synced/).waitFor();
  assert.equal(await modal.locator(".ws-primary").isVisible(),false);
  assert.deepEqual(posts,[]);
});

test("Magpie import rechecks an interrupted write and retries only the list after success",async t=>{
  const {page}=await setup(t);
  let posts=0,previews=0,reads=0;
  await page.route("**/api/import-magpie/preview",r=>{
    previews++;
    return r.fulfill({json:magpiePreview});
  });
  await page.route("**/api/import-magpie",r=>{
    if(++posts===1) return r.abort();
    return r.fulfill({json:{imported:2,skipped:1,names:["开发工作室","本地模型"]}});
  });
  await page.evaluate(()=>show("providers"));
  await page.locator("#view-providers.pv-empty #addSheet").waitFor();
  await page.locator("#importMagpie").click();
  const dialog=page.locator(".mi-dialog"),again=dialog.getByRole("button",{name:"重试"});
  await dialog.getByText(/一键导入/).click();
  await dialog.getByText(/重新预览/).waitFor();
  await again.click();
  await dialog.getByText(/一键导入/).waitFor();
  assert.equal(previews,2);
  assert.equal(posts,1);
  await page.route("**/api/providers",r=>++reads===1?r.abort():r.fulfill({json:{providers:[{id:"demo",name:"开发工作室",host:"api.example.com",key:{set:false},agents:[],models:[]}],presets:[],plugins:[],excluded:[]}}));
  await dialog.getByText(/一键导入/).click();
  await dialog.getByText(/导入已完成/).waitFor();
  await again.click();
  await page.locator("#providers .provider").filter({hasText:"开发工作室"}).waitFor();
  assert.equal(posts,2);
  assert.equal(reads,2);
});

test("Workspace search opens unpushed deliveries across projects without changing saved filters",async t=>{
  const {page,calls,go,capture}=await setup(t);
  await go("delivery");
  const root=page.locator("#view-delivery");
  await root.locator("[data-pick=projectId]").click();
  await page.locator(".ws-options .pm-item").filter({hasText:"实训平台"}).click();
  await root.getByRole("radio",{name:"异常"}).click();
  const saved=await page.evaluate(()=>localStorage["bw.filters.delivery"]);
  await page.keyboard.press("Control+k");
  const search=page.locator(".ws-search input");
  await search.fill("未推送");
  assert.equal(await page.locator(".ws-search").getByRole("button",{name:"未推送",exact:true}).count(),1);
  await search.press("Enter");
  await root.getByRole("radio",{name:"未推送",checked:true}).waitFor();
  assert.equal(await root.locator(".ws-shipment:visible").count(),2);
  await capture("search-unpushed");
  await root.getByRole("radio",{name:"全部",exact:true}).click();
  await go("today");
  await go("delivery");
  await root.getByRole("radio",{name:"异常",checked:true}).waitFor();
  assert.equal(await root.locator("[data-pick=projectId]").getAttribute("data-value"),"p0");
  assert.equal(await page.evaluate(()=>localStorage["bw.filters.delivery"]),saved);
  assert.deepEqual(calls,[]);
});

test("Workspace search opens this week's preview and keeps manual edits",async t=>{
  const {page,calls,go,capture}=await setup(t,480);
  const search=page.locator(".ws-search input");
  await page.evaluate(()=>window.workspaceAction("choose"));
  await search.fill("周报");
  assert.equal(await page.locator(".ws-search").getByRole("button",{name:"周报"}).count(),0);
  await page.locator(".ws-search [data-ws=close]").click();
  await page.locator(".ws-search").waitFor({state:"detached"});
  await page.keyboard.press("Control+k");
  await search.fill("周报");
  const shortcut=page.locator(".ws-search").getByRole("button",{name:"周报",exact:true});
  assert.equal(await shortcut.count(),1);
  await capture("search-weekly");
  await shortcut.click();
  const root=page.locator("#view-records");
  await root.locator(".wr-paper").filter({hasText:"完善操作手册评分"}).waitFor();
  await capture("search-weekly-preview");
  await root.locator("[data-pick=range]").click();
  await page.locator(".ws-options .pm-item").filter({hasText:"本月"}).click();
  await root.locator("[data-wr=edit]").click();
  await root.locator(".wr-editor").fill("我的草稿");
  await go("tasks");
  await page.keyboard.press("Control+k");
  await search.fill("周报");
  await search.press("Enter");
  await root.locator("[data-pick=range][data-value=week]").waitFor();
  assert.equal(await root.locator(".wr-editor").inputValue(),"我的草稿");
  assert.deepEqual(calls,[]);
});

test("Workspace search accepts English aliases, ignores IME confirmation and keeps task matches",async t=>{
  const {page,state,calls}=await setup(t,1360,"en");
  state.tasks[0].title="Weekly report tests";
  await page.keyboard.press("Control+k");
  const input=page.locator(".ws-search input");
  await input.fill("weekly report");
  await input.dispatchEvent("keydown",{key:"Enter",isComposing:true});
  assert.ok(await input.isVisible());
  await input.press("Enter");
  await page.locator("#view-records .wr-paper").waitFor();
  await page.keyboard.press("Control+k");
  await input.fill("unpushed");
  await input.press("Enter");
  await page.locator("#view-delivery [data-id=unpushed][aria-checked=true]").waitFor();
  await page.keyboard.press("Control+k");
  await input.fill("Week");
  await input.press("Enter");
  await page.locator(".ws-drawer").filter({hasText:"Weekly report tests"}).waitFor();
  assert.deepEqual(calls,[]);
});
