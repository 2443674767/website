import assert from 'node:assert/strict'
import { once } from 'node:events'
import { createServer as createHTTPServer } from 'node:http'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

test('Vite serves chat pages and forwards their requests under /chat/', async (t) => {
  const backend = createHTTPServer((request, response) => {
    response.setHeader('Content-Type', 'application/json')
    response.setHeader('Set-Cookie', 'chat_session=test; Path=/; HttpOnly')
    response.end(JSON.stringify({ path: request.url }))
  })
  backend.listen(0, '127.0.0.1')
  await once(backend, 'listening')
  t.after(() => new Promise((resolve) => backend.close(resolve)))
  const previous = process.env.BACKEND_URL
  process.env.BACKEND_URL = `http://127.0.0.1:${backend.address().port}`
  t.after(() => {
    if (previous === undefined) delete process.env.BACKEND_URL
    else process.env.BACKEND_URL = previous
  })

  const vite = await createServer({
    root: fileURLToPath(new URL('.', import.meta.url)),
    base: '/chat/',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { host: '127.0.0.1', port: 0, hmr: false },
  })
  t.after(() => vite.close())
  await vite.listen()
  const origin = `http://127.0.0.1:${vite.httpServer.address().port}`
  const page = await fetch(origin + '/chat/files/token')
  assert.equal(page.status, 200)
  assert.match(await page.text(), /src="\/chat\/src\/main.js"/)
  const response = await fetch(origin + '/chat/api/messages?channel_id=team')
  assert.equal(response.status, 200)
  assert.deepEqual(await response.json(), { path: '/api/messages?channel_id=team' })
  assert.equal(response.headers.get('Set-Cookie'), 'chat_session=test; Path=/chat/; HttpOnly')
})
