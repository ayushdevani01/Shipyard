import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

const source = await readFile(new URL("../lib/tool-changes.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText;
const { toolChanges, patchLines } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`);

test("the reported lib/db.ts edit renders its native patch and +1 −0, rather than replacement JSON", () => {
  const patch = "Index: lib/db.ts\n===================================================================\n--- lib/db.ts\n+++ lib/db.ts\n@@ -1,4 +1,5 @@\n+// hi this is ayush\r\n import { drizzle } from 'drizzle-orm/node-postgres';\r\n import { sql } from 'drizzle-orm';\r\n import { Pool } from 'pg';\r\n \r\n";
  const part = { id:"edit", type:"tool", tool:"edit", state:{status:"completed", input:{path:"lib/db.ts",oldString:"imports",newString:"comment and imports"}, output:"Edited lib/db.ts (1 replacement)", metadata:{files:[{file:"lib/db.ts",patch,additions:1,deletions:0,status:"modified"}],truncated:false}}};
  assert.deepEqual(toolChanges(part), [{file:"lib/db.ts",patch,additions:1,deletions:0}]);
  assert.deepEqual(patchLines(patch).filter((line) => line.kind === "added"), [{kind:"added",text:"// hi this is ayush"}]);
  assert.equal(patchLines(patch).some((line) => line.text.includes("newString")),false);
});

test("multi-file patches and legacy metadata retain per-file counts, including zero", () => {
  const part = {type:"tool",state:{status:"completed",metadata:{files:[{file:"a.ts",patch:"@@ -1 +1 @@\n-old\n+new\n"},{file:"b.ts",patch:"@@ -0,0 +1 @@\n+added\n",additions:0,deletions:0}]}}};
  assert.deepEqual(toolChanges(part).map(({file,additions,deletions})=>({file,additions,deletions})),[{file:"a.ts",additions:1,deletions:1},{file:"b.ts",additions:0,deletions:0}]);
  assert.deepEqual(toolChanges({type:"tool",state:{status:"completed",input:{filePath:"old.ts"},metadata:{diff:"-old\n+new",filediff:{file:"old.ts",additions:1,deletions:1}}}}),[{file:"old.ts",patch:"-old\n+new",additions:1,deletions:1}]);
});

test("failed, running and argument-only edits do not claim applied changes", () => {
  for (const status of ["pending","running","error","cancelled"]) {
    assert.deepEqual(toolChanges({type:"tool",state:{status,metadata:{files:[{file:"a.ts",patch:"-a\n+b"}]}}}),[]);
  }
  assert.deepEqual(toolChanges({type:"tool",tool:"edit",state:{status:"completed",input:{path:"a.ts",oldString:"a",newString:"b"}}}),[]);
  assert.deepEqual(toolChanges({type:"tool",state:{status:"completed",metadata:{diff:{old:"a",new:"b"}}}}),[]);
});

test("file headers are neutral while triple-prefix source lines inside hunks stay red/green", () => {
  const lines = patchLines("--- before.ts\n+++ after.ts\n@@ -1,2 +1,2 @@\n--- old source\n+++ new source\n context\n");
  assert.deepEqual(lines.map((line)=>line.kind),["header","header","header","removed","added","context"]);
  assert.equal(lines[3].text,"-- old source");
  assert.equal(lines[4].text,"++ new source");
});
