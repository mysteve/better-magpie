const test = require("node:test");
const assert = require("node:assert/strict");
const {dateKey, todayGroups, latestDeliveries, totals, lane, repositoryState, deliveryStatus} = require("../assets/workspace/model.js");
const day="2026-12-30";
const event={taskId:"t",repo:"app",status:"unpushed",at:"2026-12-30T07:01:03Z"};
const task={id:"t",stage:"developed",updatedAt:event.at,devDone:1,devTotal:1,verifyDone:0,verifyTotal:2};

test("plans use the local day, never move overdue work automatically",()=>{
  assert.equal(dateKey(new Date(2026,11,30,0,1)),day);
  const g=todayGroups([{...task,planDate:"2026-12-28",dueDate:"2026-12-29"}],[event],day);
  assert.equal(g.plan.length,0);
  assert.equal(g.alerts.length,1);
  assert.equal(g.concerns.get("t"),"overdue");
});
test("one task with a blocker and a failed delivery occupies one plan row",()=>{
  const g=todayGroups([{...task,stage:"blocked",planDate:day},{...task,id:"c",parentId:"t"}],
    [{...event,status:"failed"}],day);
  assert.equal(g.plan.length,1);
  assert.deepEqual(g.alerts,[]);
  assert.equal(g.concerns.get("t"),"blocked");
  assert.equal(lane({...g.plan[0],previousStage:"verifying"}),2);
});
test("a task remains completed while its delivery is outstanding",()=>{
  const done={...task,stage:"completed",completedAt:new Date(2026,11,30,9).toISOString()};
  const g=todayGroups([done],[event],day);
  assert.deepEqual(g.done,[done]);
  assert.equal(g.concerns.get("t"),"unpushed");
  assert.deepEqual(todayGroups([done],[{...event,paused:true}],day).alerts,[]);
});
test("latest delivery is scoped to a task, repository and environment",()=>{
  const latest={...event,status:"pushed",at:"2026-12-30T07:02:09Z"};
  const others=[{...event,environment:"dev"},{...event,repo:"docs"},{...event,taskId:"q"}];
  assert.deepEqual(latestDeliveries([latest,event,...others]),[latest,...others]);
});
test("progress counts child work only through its parent, excluding cancelled work",()=>{
  assert.deepEqual(totals([task,{...task,parentId:"t"},{...task,stage:"cancelled"}]),
    {devDone:1,devTotal:1,verifyDone:0,verifyTotal:2});
  assert.equal(lane(task),2);
  assert.equal(lane({...task,stage:"completed"}),3);
});

test("only the current revision can satisfy the project's delivery template",()=>{
  const dev={...event,commit:"new",environment:"dev",status:"deployed"};
  const prod={...dev,environment:"prod"};
  const project={deliveryTemplate:"multi-env",environments:["dev","prod"]};
  assert.equal(repositoryState([dev,{...prod,commit:"old"}],project).done,false);
  assert.equal(repositoryState([dev,prod],project).done,true);
  assert.equal(repositoryState([dev,{...prod,pipelineStatus:"failed"}],project).filter,"failed");
  for(const [deliveryTemplate,status] of [["local","committed"],["personal","pushed"],["team","merged"]]) {
    assert.equal(repositoryState([{...event,status}],{deliveryTemplate}).done,true);
    assert.equal(repositoryState([{...dev,status:"unknown"}],{deliveryTemplate}).done,false);
  }
  assert.equal(deliveryStatus({...dev,dirty:true}),"uncommitted");
  assert.equal(deliveryStatus({...dev,aheadCount:2}),"unpushed");
  assert.equal(todayGroups([task],[{...event,status:"pushed",pipelineStatus:"failed"}],day).concerns.get("t"),"failed");
});
