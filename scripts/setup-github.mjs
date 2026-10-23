// Loopback-only GitHub App manifest setup. Credentials are written directly to
// ignored files; neither the browser nor stdout receives secrets or private keys.
import { createServer } from "node:http";
import { randomBytes } from "node:crypto";
import { mkdir, readFile, writeFile, rename, unlink } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const directory = resolve(root, ".shipyard", "github-apps");
const envFile = resolve(root, ".shipyard", "github.env");
const origin = "http://127.0.0.1:4311";
const appURL = process.env.SHIPYARD_APP_URL || "http://127.0.0.1:3100";
const csrf = randomBytes(32).toString("hex");
const flows = new Map();
const registered = new Map();
let saving = Promise.resolve();
const purposes = ["identity", "import", "publish"];
try {
  const existing = new Map((await readFile(envFile,"utf8")).split(/\r?\n/).filter(Boolean).map((line)=>{const index=line.indexOf("=");return [line.slice(0,index),line.slice(index+1)];}));
  for (const purpose of purposes) {
    const prefix = purpose === "identity" ? "GITHUB_OAUTH" : `GITHUB_${purpose.toUpperCase()}`;
    const id=Number(existing.get(`${prefix}_APP_ID`)),slug=existing.get(`${prefix}_SLUG`);
    if (id>0 && slug) registered.set(purpose,{id,slug});
  }
} catch (e) { if (e.code!=="ENOENT") throw e; }
const escape = (value) => String(value).replace(/[&<>"']/g, (c) => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[c]);

function manifest(purpose) {
  const suffix = randomBytes(3).toString("hex");
  return {
    name: `Shipyard ${purpose[0].toUpperCase()+purpose.slice(1)} Local ${suffix}`,
    url: appURL,
    description: purpose === "identity" ? "Shipyard public identity sign-in. No repository access." : `Shipyard ${purpose} access for selected repositories only. No CI/CD.`,
    redirect_url: `${origin}/callback/${purpose}`,
    callback_urls: [purpose === "identity" ? `${appURL}/auth/github/callback` : `${appURL}/api/v1/github/${purpose}/callback`],
    setup_url: `${appURL}/dashboard`,
    public: true,
    default_permissions: purpose === "identity" ? {} : purpose === "import" ? {contents: "read", metadata: "read"} : {contents: "write", metadata: "read", repository_creation: "write"},
    default_events: [],
    request_oauth_on_install: false,
    setup_on_update: false,
  };
}

async function saveApp(purpose, data) {
  if (!Number.isSafeInteger(data.id) || !data.client_id || !data.client_secret || !data.pem || !data.slug) throw new Error("Invalid GitHub manifest conversion");
  await mkdir(directory, {recursive:true, mode:0o700});
  // Exclusive creation prevents accidentally overwriting an existing app's key.
  const keyFile = resolve(directory, `${purpose}-${data.id}.pem`);
  await writeFile(keyFile, data.pem, {mode:0o600, flag:"wx"});
  let current = "";
  try { current = await readFile(envFile, "utf8"); } catch (e) { if (e.code !== "ENOENT") throw e; }
  const values = new Map(current.split(/\r?\n/).filter((line) => line && !line.startsWith("#")).map((line) => { const index=line.indexOf("="); return [line.slice(0,index),line.slice(index+1)]; }));
  if (!values.has("SHIPYARD_SESSION_SECRET")) values.set("SHIPYARD_SESSION_SECRET", randomBytes(48).toString("base64url"));
  if (!values.has("SHIPYARD_AES_KEY")) values.set("SHIPYARD_AES_KEY", process.env.SHIPYARD_AES_KEY || randomBytes(32).toString("base64"));
  const prefix = purpose === "identity" ? "GITHUB_OAUTH" : `GITHUB_${purpose.toUpperCase()}`;
  values.set(`${prefix}_CLIENT_ID`, data.client_id);
  values.set(`${prefix}_CLIENT_SECRET`, data.client_secret);
  values.set(`${prefix}_APP_ID`, String(data.id));
  values.set(`${prefix}_SLUG`, data.slug);
  values.set(`${prefix}_PRIVATE_KEY_FILE`, keyFile);
  if (purpose === "identity") values.set("GITHUB_OAUTH_CALLBACK_URL", `${appURL}/auth/github/callback`);
  // Restrict environment values to a single line. No shell is used to load this file.
  if ([...values.values()].some((value) => /[\r\n\0]/.test(value))) throw new Error("Invalid credential format");
  const temporary = `${envFile}.${randomBytes(6).toString("hex")}.tmp`;
  try {
    await writeFile(temporary, [...values].map(([key,value]) => `${key}=${value}`).join("\n")+"\n", {mode:0o600,flag:"wx"});
    await rename(temporary,envFile);
  } finally { await unlink(temporary).catch((e)=>{if(e.code!=="ENOENT")throw e;}); }
  registered.set(purpose, {id:data.id, slug:data.slug});
}

function html(res, content, status=200) {
  res.writeHead(status, {"Content-Type":"text/html; charset=utf-8", "Cache-Control":"no-store", "Referrer-Policy":"no-referrer", "X-Frame-Options":"DENY"});
  res.end(`<!doctype html><meta charset="utf-8"><title>Shipyard GitHub setup</title><style>body{max-width:720px;margin:60px auto;padding:0 24px;background:#111;color:#eee;font:15px/1.6 system-ui}button{padding:10px 16px;border:1px solid #444;border-radius:7px;background:#222;color:white;cursor:pointer}section{border-top:1px solid #333;padding:20px 0}a{color:#ccc}</style>${content}`);
}

const server = createServer(async (req,res) => {
  try {
    if (req.headers.host !== "127.0.0.1:4311") { res.writeHead(403); res.end(); return; }
    const url = new URL(req.url,origin);
    if (req.method === "GET" && url.pathname === "/") {
      res.setHeader("Set-Cookie", `shipyard_setup=${csrf}; HttpOnly; SameSite=Lax; Path=/; Max-Age=3600`);
      html(res,`<h1>Shipyard GitHub Apps</h1><p>Register three separate Apps on your GitHub account. Review each permission set on GitHub. Registration does not grant repository access; install Import and Publish for <b>Only select repositories</b>.</p><p>No workflows, webhook subscriptions, or CI/CD are created. Credentials stay in ignored local files.</p>${purposes.map((purpose) => `<section><h2>${escape(purpose)}</h2><p>${purpose === "identity" ? "Public identity only, zero repository permissions." : purpose === "import" ? "Contents read, Metadata read." : "Contents write, Metadata read, Repository creation write. New repositories are private."}</p>${registered.has(purpose) ? `<p>Registered App ${registered.get(purpose).id}: ${escape(registered.get(purpose).slug)}</p>` : `<form action="/prepare/${purpose}" method="post"><input type="hidden" name="csrf" value="${csrf}"><button>Register ${purpose} App on GitHub</button></form>`}</section>`).join("")}<p>After all three registrations: restart with <code>./scripts/dev-local.ps1 -GitHubAuth</code>. Stop this setup server with Ctrl+C when finished.</p>`);
      return;
    }
    const [ ,action,purpose] = url.pathname.split("/");
    if (!purposes.includes(purpose)) { res.writeHead(404); res.end(); return; }
    if (action === "prepare" && req.method === "POST") {
      // Embedded form navigation can use an opaque (null) Origin. The random
      // form token AND HttpOnly session cookie are always required; Origin
      // checking is additional protection when a concrete origin is supplied.
      if ((req.headers.origin && req.headers.origin !== origin && req.headers.origin !== "null") || !req.headers.cookie?.split("; ").includes(`shipyard_setup=${csrf}`)) {
        html(res,"<h1>Setup request blocked</h1><p>Open this setup URL directly in Chrome or Edge. This browser did not supply the required same-origin request and setup cookie.</p><a href='/'>Back to setup</a>",403); return;
      }
      let raw = "";
      for await (const chunk of req) { raw += chunk; if (raw.length > 4096) { res.writeHead(413); res.end(); return; } }
      if (new URLSearchParams(raw).get("csrf") !== csrf || registered.has(purpose)) { res.writeHead(403); res.end(); return; }
      const state = randomBytes(32).toString("hex");
      flows.set(state,{purpose,expires:Date.now()+10*60_000});
      const appManifest = manifest(purpose);
      html(res,`<p>Continue to GitHub to review and create the ${escape(purpose)} App.</p><form action="https://github.com/settings/apps/new?state=${state}" method="post"><input type="hidden" name="manifest" value="${escape(JSON.stringify(appManifest))}"><button>Continue to GitHub</button></form>`);
      return;
    }
    if (action === "callback" && req.method === "GET") {
      const state = url.searchParams.get("state") || "";
      const flow = flows.get(state); flows.delete(state);
      if (!flow || flow.purpose !== purpose || flow.expires < Date.now() || !req.headers.cookie?.split("; ").includes(`shipyard_setup=${csrf}`)) { html(res,"<h1>Invalid or expired setup session</h1><a href='/'>Start again</a>",400); return; }
      const code = url.searchParams.get("code") || "";
      if (!/^[a-zA-Z0-9_-]+$/.test(code)) throw new Error("Invalid manifest code");
      const response = await fetch(`https://api.github.com/app-manifests/${code}/conversions`,{method:"POST",headers:{Accept:"application/vnd.github+json","User-Agent":"Shipyard-Local-Setup","X-GitHub-Api-Version":"2026-03-10"},signal:AbortSignal.timeout(30_000),redirect:"error"});
      if (!response.ok) throw new Error("GitHub conversion failed");
      const credentials = await response.json();
      const operation = saving.catch(()=>{}).then(()=>saveApp(purpose,credentials));
      saving = operation;
      await operation;
      res.writeHead(303,{Location:"/","Cache-Control":"no-store","Referrer-Policy":"no-referrer"}); res.end(); return;
    }
    res.writeHead(404); res.end();
  } catch {
    // Never log provider response bodies or credential-bearing callback URLs.
    html(res,"<h1>Setup could not finish</h1><p>No credentials are displayed here. Check GitHub App settings before retrying registration.</p><a href='/'>Back to setup</a>",500);
  }
});
server.listen(4311,"127.0.0.1",()=>process.stdout.write(`Shipyard GitHub setup: ${origin}\nCredentials are written only to ignored .shipyard files.\n`));
