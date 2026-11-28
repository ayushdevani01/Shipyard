import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { cp, mkdtemp, mkdir, rm, symlink } from 'node:fs/promises';
import net from 'node:net';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import test from 'node:test';

const repo = fileURLToPath(new URL('../../', import.meta.url));
test('Vite starter preview injects a picker bridge and exact JSX source locations', { timeout: 30000 }, async () => {
  const root = await mkdtemp(path.join(repo, 'tmp/picker-test-'));
  const source = path.join(repo, 'templates/react-clothing');
  let child;
  try {
    await cp(source, root, { recursive: true, filter: file => !['node_modules', 'dist'].includes(path.basename(file)) });
    await symlink(path.join(source, 'node_modules'), path.join(root, 'node_modules'), 'junction');
    await mkdir(path.join(root, '.shipyard-preview'));
    await cp(path.join(repo, 'src/service/previewtools/assets'), path.join(root, '.shipyard-preview'), { recursive: true });
    const listener = net.createServer().listen(0, '127.0.0.1');
    await once(listener, 'listening');
    const port = listener.address().port;
    await new Promise(resolve => listener.close(resolve));
    child = spawn(process.execPath, [path.join(source, 'node_modules/vite/bin/vite.js'), '--config', '.shipyard-preview/vite.config.mjs', '--host', '127.0.0.1', '--port', String(port)], {
      cwd: root, env: { ...process.env, SHIPYARD_PREVIEW_BASE_PATH: '/p/picker-test' }, stdio: 'ignore',
    });
    const base = `http://127.0.0.1:${port}/p/picker-test/`;
    let html;
    for (let attempt = 0; attempt < 100; attempt++) {
      try { const response = await fetch(base); if (response.ok) { html = await response.text(); break; } } catch { /* Wait for Vite. */ }
      await delay(100);
    }
    assert.match(html, /\/p\/picker-test\/@id\/virtual:shipyard-preview/);
    const bridge = await (await fetch(base + '@id/virtual:shipyard-preview')).text();
    assert.match(bridge, /shipyard:picker_ready/);
    assert.match(bridge, /event\.source !== window\.parent/);
    const app = await (await fetch(base + 'src/pages/Home.tsx')).text();
    assert.match(app, /data-locatorjs/);
    assert.match(app, /src\/pages\/Home\.tsx:84:9/);
    const image = await fetch(base + 'wordmark.svg');
    assert.equal(image.headers.get('content-type'), 'image/svg+xml');
  } finally {
    if (child) { const exited = once(child, 'exit'); child.kill(); await exited; }
    await rm(root, { recursive: true, force: true });
  }
});
