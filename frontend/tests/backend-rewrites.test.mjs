import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";

const require = createRequire(import.meta.url);
const config = require("../next.config.js");

async function rewritesWith(values) {
  const old = Object.fromEntries(Object.keys(values).map((key) => [key, process.env[key]]));
  try {
    for (const [key, value] of Object.entries(values)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
    return (await config.rewrites()).beforeFiles;
  } finally {
    for (const [key, value] of Object.entries(old)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  }
}

test("Vercel login and callback rewrites use the public origin even with a loopback internal setting", async () => {
  const routes = await rewritesWith({ VERCEL: "1", SHIPYARD_API_INTERNAL_URL: "http://127.0.0.1:8088", SHIPYARD_API_PUBLIC_URL: undefined });
  assert.equal(routes.find((route) => route.source === "/api/:path*").destination, "https://api.ship-yard.page/:path*");
  assert.equal(routes.find((route) => route.source === "/auth/github").destination, "https://api.ship-yard.page/auth/github");
  assert.equal(routes.find((route) => route.source === "/auth/github/callback").destination, "https://api.ship-yard.page/auth/github/callback");
});

test("EC2/local hosting retains internal routing, while Vercel supports a configured public origin", async () => {
  const local = await rewritesWith({ VERCEL: undefined, SHIPYARD_API_INTERNAL_URL: "http://127.0.0.1:8088", SHIPYARD_API_PUBLIC_URL: "https://ignored.example" });
  assert.equal(local[0].destination, "http://127.0.0.1:8088/:path*");
  const hosted = await rewritesWith({ VERCEL: "1", SHIPYARD_API_PUBLIC_URL: "https://backend.example/" });
  assert.equal(hosted[0].destination, "https://backend.example/:path*");
});
