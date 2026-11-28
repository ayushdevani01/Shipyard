import { spawn } from "node:child_process";
import { cp, mkdir, mkdtemp, readFile, readdir, realpath, rename, rm, stat, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const options = process.argv.slice(2);
const root = await realpath(options.find((option) => !option.startsWith("--")) ?? fileURLToPath(new URL("../templates", import.meta.url)));
const destination = path.join(root, "live");
const excluded = new Set([".git", ".next", ".opencode", "node_modules", "dist", "out"]);
const exists = async (file) => stat(file).then(() => true, (error) => {
  if (error.code === "ENOENT") return false;
  throw error;
});

const builtins = [
  ["react-vite", "blank"], ["react-landing", "landing"],
  ["react-portfolio", "portfolio"], ["react-dashboard", "dashboard"],
].map(([id, variant]) => ({ id, variant, source: path.join(root, "react-vite"), group: "react-vite" }));
const independent = ["react-lume-studio", "react-clothing", "nextjs-postgres"].map((id) => ({ id, source: path.join(root, id), group: id }));
const centoRoot = path.join(root, "cento");
const cento = await readdir(centoRoot, { withFileTypes: true }).catch((error) => {
  if (error.code === "ENOENT") return [];
  throw error;
});
const imported = cento.filter((entry) => entry.isDirectory() && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(entry.name) && entry.name !== "previews")
  .map(({ name }) => ({ id: `react-cento-${name}`, source: path.join(centoRoot, name), group: "cento" }));
const animatedRoot = path.join(root, "animated");
const animatedEntries = await readdir(animatedRoot, { withFileTypes: true }).catch((error) => {
  if (error.code === "ENOENT") return [];
  throw error;
});
const animated = animatedEntries
  .filter((entry) => entry.isDirectory() && /^(?:react|web)-animated-[a-z0-9]+(?:-[a-z0-9]+)*$/.test(entry.name))
  .map(({ name }) => ({ id: name, source: path.join(animatedRoot, name), group: name }));
const pending = [];
for (const starter of [...builtins, ...independent, ...animated, ...imported]) {
  if (!options.includes("--if-missing") || !(await exists(path.join(destination, starter.id, "index.html")))) {
    pending.push(starter);
  }
}
if (!pending.length) process.exit(0);

function run(command, args, cwd) {
  return new Promise((resolve, reject) => {
    const npmOnWindows = command === "npm" && process.platform === "win32";
    const child = spawn(npmOnWindows ? "cmd.exe" : command, npmOnWindows ? ["/d", "/c", "npm", ...args] : args,
      { cwd, stdio: ["ignore", "pipe", "pipe"] });
    let output = "";
    child.stdout.on("data", (chunk) => { output += chunk; });
    child.stderr.on("data", (chunk) => { output += chunk; });
    child.on("error", reject);
    child.on("close", (code) => code === 0 ? resolve() : reject(new Error(`${command} failed in ${cwd}\n${output}`)));
  });
}

const staging = await mkdtemp(path.join(root, ".live-build-"));
const groups = new Map();
try {
  await mkdir(destination, { recursive: true });
  console.log(`Building ${pending.length} live starter previews…`);
  const prepareGroup = (starter) => {
    if (!groups.has(starter.group)) {
      groups.set(starter.group, (async () => {
        const dir = path.join(staging, starter.group);
        await mkdir(dir);
        for (const file of ["package.json", "package-lock.json"]) {
          await cp(path.join(starter.source, file), path.join(dir, file));
        }
        await run("npm", ["ci", "--no-audit", "--no-fund"], dir);
        return dir;
      })());
    }
    return groups.get(starter.group);
  };

  async function build(starter) {
    const group = await prepareGroup(starter);
    const dir = path.join(group, starter.id);
    const base = `/starters/${starter.id}`;
    const isNext = starter.id === "nextjs-postgres";
    await cp(starter.source, dir, { recursive: true, filter: (file) => {
      const relative = path.relative(starter.source, file);
      const name = path.basename(file);
      return !excluded.has(name) && !/^\.env(?:\.|$)/.test(name) && !(isNext && relative === path.join("app", "api"));
    } });
    if (starter.variant) await cp(path.join(dir, "_starters", `${starter.variant}.jsx`), path.join(dir, "src", "App.jsx"));

    if (isNext) {
      const configPath = path.join(dir, "next.config.js");
      const config = await readFile(configPath, "utf8");
      await writeFile(configPath, `${config}\nObject.assign(module.exports, { output: 'export', basePath: ${JSON.stringify(base)}, trailingSlash: true });\n`);
      const pagePath = path.join(dir, "app", "page.tsx");
      const page = await readFile(pagePath, "utf8");
      await writeFile(pagePath, page.replace("import { queryNow } from '@/lib/db';", "").replace("await queryNow()", "null as Date | null"));
      await run(process.execPath, [path.join(group, "node_modules/next/dist/bin/next"), "build"], dir);
    } else {
      await run(process.execPath, [path.join(group, "node_modules/vite/bin/vite.js"), "build", "--base", `${base}/`], dir);
    }

    const target = path.join(destination, starter.id);
    const backup = path.join(staging, `old-${starter.id}`);
    const output = path.join(dir, isNext ? "out" : "dist");
    if (!(await exists(path.join(output, "index.html")))) throw new Error(`Missing output for ${starter.id}`);
    if (await exists(target)) await rename(target, backup);
    try {
      await rename(output, target);
    } catch (error) {
      if (await exists(backup)) await rename(backup, target);
      throw error;
    }
  }

  let next = 0;
  const failures = [];
  const workers = Array.from({ length: Math.min(6, pending.length) }, async () => {
    while (next < pending.length) {
      const starter = pending[next++];
      try { await build(starter); }
      catch (error) { failures.push(new Error(`Could not build ${starter.id}`, { cause: error })); }
    }
  });
  await Promise.all(workers);
  if (failures.length) throw new AggregateError(failures, "Some starter previews failed");
  console.log(`Built ${pending.length} live starter previews.`);
} finally {
  if (path.dirname(staging) === root && path.basename(staging).startsWith(".live-build-")) {
    await rm(staging, { recursive: true, force: true, maxRetries: 5 });
  }
}
