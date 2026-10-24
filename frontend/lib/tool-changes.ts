import type { AgentPart } from "./agent-state";

export type PatchLine = {
  kind: "added" | "removed" | "context" | "header";
  text: string;
};
export type ToolChange = {
  file: string;
  patch: string;
  additions: number;
  deletions: number;
};

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}
function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}
function count(value: unknown, fallback: number): number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0
    ? value
    : fallback;
}

// Hunk state distinguishes an added line such as "+++counter" from a file header.
export function patchLines(patch: string): PatchLine[] {
  const lines = patch.replace(/\r\n/g, "\n").split("\n");
  if (lines.at(-1) === "") lines.pop();
  const hasHunks = lines.some((line) => /^@@\s/.test(line));
  let inHunk = !hasHunks;
  return lines.map((line, index) => {
    if (/^(?:diff --git |Index: |={3,}$)/.test(line)) {
      inHunk = false;
      return { kind: "header", text: line };
    }
    if (/^@@\s/.test(line)) {
      inHunk = true;
      return { kind: "header", text: line };
    }
    const fileHeader =
      !inHunk ||
      (!hasHunks &&
        ((/^---\s/.test(line) && /^\+\+\+\s/.test(lines[index + 1] ?? "")) ||
          (/^\+\+\+\s/.test(line) && /^---\s/.test(lines[index - 1] ?? ""))));
    if (fileHeader && /^(?:---|\+\+\+)\s/.test(line))
      return { kind: "header", text: line };
    if (inHunk && line.startsWith("+"))
      return { kind: "added", text: line.slice(1) };
    if (inHunk && line.startsWith("-"))
      return { kind: "removed", text: line.slice(1) };
    return {
      kind: "context",
      text: inHunk && line.startsWith(" ") ? line.slice(1) : line,
    };
  });
}

// Use only reported, successful edits. Tool arguments alone are not evidence
// that a change was applied (or how many replacements were made).
export function toolChanges(part: AgentPart): ToolChange[] {
  if (part.type !== "tool" || part.state?.status !== "completed") return [];
  const metadata = record(part.state.metadata);
  const input = record(part.state.input);
  const file = text(input.filePath) || text(input.path) || text(input.file);
  const nativeFiles = Array.isArray(metadata.files)
    ? metadata.files.map(record)
    : [];
  const legacy = record(metadata.filediff);
  const files = nativeFiles.length
    ? nativeFiles
    : [
        {
          ...legacy,
          file: text(legacy.file) || file,
          patch: text(metadata.diff) || text(metadata.patch),
        },
      ];
  return files.flatMap((item) => {
    const patch = text(item.patch) || text(item.diff);
    const path =
      text(item.file) || text(item.filePath) || text(item.path) || file;
    if (!path || !patch) return [];
    const lines = patchLines(patch);
    return [
      {
        file: path,
        patch,
        additions: count(
          item.additions,
          lines.filter((line) => line.kind === "added").length,
        ),
        deletions: count(
          item.deletions,
          lines.filter((line) => line.kind === "removed").length,
        ),
      },
    ];
  });
}
