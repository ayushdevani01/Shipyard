import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import net from 'node:net'
import { fileURLToPath } from 'node:url'
import { setTimeout as delay } from 'node:timers/promises'
import test from 'node:test'

test('workspace preview serves public assets under a base path without a trailing slash', { timeout: 30000 }, async () => {
  const listener = net.createServer()
  listener.listen(0, '127.0.0.1')
  await once(listener, 'listening')
  const port = listener.address().port
  await new Promise(resolve => listener.close(resolve))
  const root = fileURLToPath(new URL('../', import.meta.url))
  const prefix = '/p/clothing-preview-regression'
  const child = spawn(process.execPath, [fileURLToPath(new URL('../node_modules/vite/bin/vite.js', import.meta.url)), '--host', '127.0.0.1', '--port', String(port), '--strictPort'], {
    cwd: root, env: { ...process.env, SHIPYARD_PREVIEW_BASE_PATH: prefix }, stdio: 'ignore',
  })
  const exited = once(child, 'exit')
  const origin = `http://127.0.0.1:${port}`
  try {
    let module
    for (let attempt = 0; attempt < 100; attempt++) {
      try {
        const response = await fetch(`${origin}${prefix}/src/components/Navbar.tsx`)
        if (response.ok) { module = await response.text(); break }
      } catch { /* Wait for the actual Vite process to become ready. */ }
      await delay(100)
    }
    assert.ok(module, 'Vite must start and transform the navbar')
    const env = JSON.parse(module.match(/import\.meta\.env = (\{[^\n]+?\});/)[1])
    assert.equal(env.BASE_URL, `${prefix}/`)
    for (const [asset, mime] of [['wordmark.svg', 'image/svg+xml'], ['hero-main.jpg', 'image/jpeg']]) {
      const response = await fetch(`${origin}${env.BASE_URL}${asset}`)
      assert.equal(response.status, 200, asset)
      assert.ok(response.headers.get('content-type').startsWith(mime), asset)
      assert.ok((await response.arrayBuffer()).byteLength > 100, asset)
    }
  } finally {
    child.kill()
    await exited
  }
})
