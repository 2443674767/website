import { test, expect } from '@playwright/test'

const name = '车友 #木&火🚗'
const mapPath = '/?entry=test#' + new URLSearchParams({ map_nickname: name })
async function session(page, restored) {
  const logins = []
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/me') return route.fulfill(restored
      ? { json: restored } : { status: 401, json: { error: '请先登录' } })
    if (path === '/api/login') {
      const input = route.request().postDataJSON()
      logins.push(input)
      restored = { id: 'map-guest', nickname: input.nickname }
      return route.fulfill({ json: restored })
    }
    if (path === '/api/channels') return route.fulfill({ json: [{ id: 'public', name: '公共频道' }] })
    return route.fulfill({ json: [] })
  })
  await page.routeWebSocket('**/ws*', ws => ws.send(JSON.stringify({ type: 'ready' })))
  return logins
}

for (const previous of [undefined, { id: 'prior', nickname: '原游客' }]) {
  test('map visit enters chat with the current map name for ' + (previous ? 'an existing guest' : 'a new guest'), async ({ page }) => {
    const logins = await session(page, previous)
    await page.goto(mapPath)
    await expect(page.locator('#my-name')).toHaveText(name)
    expect(logins).toEqual([{ from_map: true, nickname: name }])
    expect(new URL(page.url()).hash).toBe('')
    expect(new URL(page.url()).search).toBe('?entry=test')
    await page.reload()
    await expect(page.locator('#my-name')).toHaveText(name)
    expect(logins).toHaveLength(1)
  })
}

for (const previous of [{ id: 'user', nickname: '已登录', account_id: 'account-id' }, { id: 'guest', nickname: name }]) {
  test('map visit preserves the ' + (previous.account_id ? 'account' : 'matching guest') + ' session', async ({ page }) => {
    const logins = await session(page, previous)
    await page.goto(mapPath)
    await expect(page.locator('#my-name')).toHaveText(previous.nickname)
    expect(logins).toHaveLength(0)
    expect(new URL(page.url()).hash).toBe('')
  })
}
