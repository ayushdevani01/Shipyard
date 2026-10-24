import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

const source = await readFile(
  new URL("../lib/voice-audio.ts", import.meta.url),
  "utf8",
);
const compiled = ts.transpileModule(source, {
  compilerOptions: {
    module: ts.ModuleKind.ESNext,
    target: ts.ScriptTarget.ES2020,
  },
}).outputText;
const { monoAudio } = await import(
  `data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`
);
test("voice audio downmixes without mutating input and rejects silence/oversized recordings", () => {
  const left = new Float32Array([0.5, -0.5]);
  assert.deepEqual(
    [...monoAudio([left, new Float32Array([0.3, -0.3])])].map((x) =>
      Math.round(x * 10),
    ),
    [4, -4],
  );
  assert.deepEqual([...left], [0.5, -0.5]);
  assert.throws(() => monoAudio([new Float32Array(16000)]), /silent/);
  assert.throws(() => monoAudio([new Float32Array(16000 * 63)]), /too long/);
  assert.throws(() => monoAudio([]), /No microphone/);
});
