import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

async function sourceModule(path) {
  const source = await readFile(new URL(path, import.meta.url), "utf8");
  const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  return import(`data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`);
}
const { isSubagentPart, subagentView, subagentResult } = await sourceModule("../lib/subagent.ts");
const { initialAgentState, reduceAgentEvent } = await sourceModule("../lib/agent-state.ts");

function task(number, status = "completed") {
  return { id:`tool:call-${number}`,messageID:"message",type:"tool",tool:"subagent",state:{
    input:{agent:"explore",description:`Return number ${number}`,prompt:`Reply with exactly ${number}`},
    metadata:{sessionID:`child-${number}`,status},status,
    output:status === "completed" ? `<subagent sessionID="child-${number}" state="completed">\n${number}\n</subagent>` : "",
  }};
}
function event(seq, part) {
  return {type:"agent_event",seq,ts:seq,payload:{schema:"shipyard.opencode.v1",event:{type:"message.part.updated",properties:{part}}}};
}

test("the native four-subagent run presents four named tasks and plain results", () => {
  const views = [1,2,3,4].map((number) => subagentView(task(number)));
  assert.deepEqual(views.map((view) => view.result),["1","2","3","4"]);
  assert.deepEqual(views.map((view) => view.title),[1,2,3,4].map((number) => `Return number ${number}`));
  for (const view of views) {
    assert.equal(view.label,"Done");
    assert.equal(view.agent,"explore");
    assert.ok(!view.result.includes("<subagent"));
    assert.ok(view.details.output.includes("<subagent"),"technical details retain the original transport");
  }
});

test("native progress updates keep a single live card through completion and replay", () => {
  const events = [event(1,task(1,"pending")),event(2,task(1,"running")),event(3,task(1))];
  let state = reduceAgentEvent(initialAgentState,events[0]);
  assert.equal(subagentView(state.messages[0].parts[0]).label,"Queued");
  state = reduceAgentEvent(state,events[1]);
  assert.equal(subagentView(state.messages[0].parts[0]).label,"Running");
  state = reduceAgentEvent(state,events[2]);
  assert.equal(state.messages[0].parts.length,1);
  assert.equal(subagentView(state.messages[0].parts[0]).result,"1");
  assert.deepEqual(events.reduce(reduceAgentEvent,initialAgentState),state);
});

test("failed, cancelled and background-running tasks do not masquerade as successful", () => {
  const failed = task(1,"error");
  failed.state.error = {message:"Provider unavailable"};
  assert.equal(subagentView(failed).result,"Provider unavailable");
  assert.equal(subagentView(failed).label,"Failed");
  const stopped = task(1,"cancelled");
  stopped.state.metadata.status = "running";
  assert.equal(subagentView(stopped).label,"Stopped");
  const background = task(1);
  background.state.metadata.status = "running";
  assert.equal(subagentView(background).label,"Running");
});

test("subagent output accepts text content and structured text without deleting ordinary results", () => {
  const content = task(1);
  delete content.state.output;
  content.state.content = [{type:"text",text:'<subagent sessionID="child">\n**Finished**\n</subagent>'}];
  assert.equal(subagentView(content).result,"**Finished**");
  assert.equal(subagentResult(JSON.stringify({output:'<subagent state="completed">2</subagent>'})),"2");
  assert.equal(subagentResult("No changes needed."),"No changes needed.");
  assert.equal(subagentResult("<subagent>one</subagent> suffix"),"<subagent>one</subagent> suffix");
});

test("legacy task parts are recognized without classifying ordinary tools as agents", () => {
  assert.equal(isSubagentPart({id:"t",type:"tool",tool:"task"}),true);
  assert.equal(isSubagentPart({id:"t",type:"subtask"}),true);
  assert.equal(isSubagentPart({id:"t",type:"tool",tool:"read"}),false);
  assert.doesNotThrow(() => subagentView({id:"bad",type:"tool",tool:"subagent",state:{input:[],metadata:[],output:42}}));
});
