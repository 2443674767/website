import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'

const API = '/api/webmaster/messages'
const entryName = '给站长留言'

async function register(page, password = randomUUID()) {
  const name = '留言' + randomUUID().slice(0, 8)
  await page.getByRole('button', { name: '注册账号', exact: true }).click()
  await page.getByLabel('用户名', { exact: true }).fill(name)
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '注册并进入', exact: true }).click()
  return { name, password }
}

async function login(page, account) {
  await page.getByLabel('用户名', { exact: true }).fill(account.name)
  await page.getByLabel('密码', { exact: true }).fill(account.password)
  await page.getByRole('button', { name: '登录并进入', exact: true }).click()
}

test('guest switches to an account from the feedback dialog without exposing a channel composer there', async ({ page }) => {
  await page.goto('/')
  await page.getByLabel('你的昵称').fill('留言游客')
  await page.getByRole('button', { name: '进入聊天室', exact: true }).click()
  await page.getByRole('button', { name: entryName, exact: true }).click()
  const dialog = page.getByRole('dialog', { name: entryName })
  await expect(dialog.getByRole('textbox')).toHaveCount(0)
  await expect(dialog.getByRole('button', { name: '源大侠的小助理', exact: true })).toBeVisible()
  await expect(dialog.getByText(/昵称游客/)).toBeVisible()
  await dialog.getByRole('button', { name: '切换到账号登录' }).click()
  await expect(page.getByLabel('用户名', { exact: true })).toBeVisible()
  await expect(page).toHaveURL(/#feedback$/)
})

test('a private submission retries the same request after a lost response and appears once with its receipt', async ({ page }) => {
  const text = '请在周记里聊聊这个项目。<b>走访</b>'
  let stored
  const attempts = []
  await page.route('**' + API, async route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { history_scope: 'account', messages: stored ? [stored] : [] } })
    const body = route.request().postDataJSON()
    attempts.push(body)
    stored = { id: 42, text: body.text, created_at: '2026-11-30T08:00:00Z' }
    if (attempts.length === 1) return route.abort()
    return route.fulfill({ json: stored })
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#feedback')
  await expect(page.getByLabel('用户名', { exact: true })).toBeVisible()
  await register(page)
  const dialog = page.getByRole('dialog', { name: entryName })
  const compose = dialog.getByLabel('留言内容', { exact: true })
  await compose.fill(text)
  await dialog.getByRole('button', { name: '提交留言' }).click()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await expect(compose).toHaveValue(text)
  await dialog.getByRole('button', { name: '提交留言' }).click()
  await expect(dialog.getByText(text, { exact: true })).toHaveCount(1)
  await expect(dialog.getByRole('status').filter({ hasText: '#42' })).toBeVisible()
  expect(attempts).toHaveLength(2)
  expect(attempts[0].client_id).toBeTruthy()
  expect(attempts[1]).toEqual(attempts[0])
  await expect(compose).toHaveValue('')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(page.locator('#messages')).not.toContainText(text)
  await page.getByRole('button', { name: entryName, exact: true }).click()
  await expect(dialog.getByText(text, { exact: true })).toHaveCount(1)
})

test('private history is available to its author and absent from another account and public chat', async ({ browser }) => {
  test.skip(!process.env.DATABASE_URL, '需要 PostgreSQL 留言队列')
  const author = await browser.newContext()
  const other = await browser.newContext()
  try {
    const a = await author.newPage(), b = await other.newPage()
    const text = '私密留言-' + randomUUID()
    await a.goto('/#feedback')
    const account = await register(a)
    const dialog = a.getByRole('dialog', { name: entryName })
    await dialog.getByLabel('留言内容', { exact: true }).fill(text)
    await dialog.getByRole('button', { name: '提交留言' }).click()
    await expect(dialog.getByText(text, { exact: true })).toBeVisible()
    await a.reload()
    await expect(dialog.getByText(text, { exact: true })).toBeVisible()
    await b.goto('/#feedback')
    await login(b, account)
    const otherDialog = b.getByRole('dialog', { name: entryName })
    await expect(otherDialog.getByText(text, { exact: true })).toBeVisible()
    await otherDialog.getByRole('button', { name: '关闭', exact: true }).click()
    await b.getByRole('button', { name: '退出登录' }).click()
    await b.goto('/#feedback')
    await register(b)
    await expect(b.getByRole('dialog', { name: entryName }).getByText('还没有留言。')).toBeVisible()
    expect(await (await b.request.get(API)).json()).toEqual({ messages: [], history_scope: 'account' })
    expect(await (await b.request.get('/api/messages')).text()).not.toContain(text)
  } finally {
    await Promise.all([author.close(), other.close()])
  }
})

test('passwordless registration can send with the current-session history notice', async ({ page }) => {
  await page.route('**' + API, route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { messages: [], history_scope: 'session' } })
    return route.fulfill({ json: { id: 9, text: route.request().postDataJSON().text, created_at: '2026-11-30T08:00:00Z' } })
  })
  await page.goto('/#feedback')
  await page.getByRole('button', { name: '注册账号', exact: true }).click()
  await page.getByLabel('用户名', { exact: true }).fill('无密' + randomUUID().slice(0, 8))
  await page.getByRole('button', { name: '注册并进入', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: entryName })
  await expect(dialog.getByText(/退出登录或更换设备后/)).toBeVisible()
  await dialog.getByLabel('留言内容', { exact: true }).fill('来自当前会话')
  await dialog.getByRole('button', { name: '提交留言' }).click()
  await expect(dialog.getByText('来自当前会话', { exact: true })).toBeVisible()
})

test('an empty-password account loses access to its earlier private submissions after logging in again', async ({ page }) => {
  test.skip(!process.env.DATABASE_URL, '需要 PostgreSQL 留言队列')
  await page.goto('/#feedback')
  const account = await register(page, '')
  const dialog = page.getByRole('dialog', { name: entryName })
  await expect(dialog.getByText(/退出登录或更换设备后/)).toBeVisible()
  const text = '会话私密留言-' + randomUUID()
  await dialog.getByLabel('留言内容', { exact: true }).fill(text)
  await dialog.getByRole('button', { name: '提交留言' }).click()
  await expect(dialog.getByText(text, { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  await page.getByRole('button', { name: '退出登录' }).click()
  await page.goto('/#feedback')
  await login(page, account)
  await expect(dialog.getByText('还没有留言。')).toBeVisible()
  expect(await (await page.request.get(API)).json()).toEqual({ messages: [], history_scope: 'session' })
})

test('reopening private history during pagination keeps the latest page', async ({ page }) => {
  const rows = Array.from({ length: 51 }, (_, i) => ({
    id: 51 - i, text: '旧记录-' + (51 - i), created_at: '2026-11-30T08:00:00Z',
  }))
  let opened = 0, releaseOlder
  const gate = new Promise(resolve => { releaseOlder = resolve })
  await page.route('**' + API + '*', async route => {
    const before = new URL(route.request().url()).searchParams.get('before')
    let messages
    if (before) {
      await gate
      messages = rows.filter(row => row.id < Number(before))
    } else {
      opened++
      if (opened > 1) rows.unshift({ id: 52, text: '新设备上的留言', created_at: '2026-12-01T07:00:00Z' })
      messages = rows.slice(0, 50)
    }
    return route.fulfill({ json: { messages, history_scope: 'account' } })
  })
  await page.goto('/#feedback')
  await register(page)
  const dialog = page.getByRole('dialog', { name: entryName })
  const paging = page.waitForRequest(request => request.url().includes(API + '?before=2'))
  await dialog.getByRole('button', { name: '查看更早的留言' }).click()
  await paging
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: entryName, exact: true }).click()
  try {
    await expect(dialog.getByText('新设备上的留言', { exact: true })).toBeVisible()
  } finally {
    releaseOlder()
  }
  await expect(dialog.getByText('旧记录-1', { exact: true })).toHaveCount(0)
  await dialog.getByRole('button', { name: '查看更早的留言' }).click()
  await expect(dialog.getByText('旧记录-1', { exact: true })).toBeVisible()
})

test('feedback binds reads and writes to the open session and clears the dialog after a session switch', async ({ page }) => {
  const guards = []
  const previous = { id: 5, text: '原账号私密记录', created_at: '2026-11-30T08:00:00Z' }
  await page.route('**' + API, route => {
    guards.push(route.request().headers()['x-expected-session'])
    if (route.request().method() === 'GET') return route.fulfill({ json: { history_scope: 'account', messages: [previous] } })
    return route.fulfill({ status: 409, json: { code: 'session_changed', error: '登录会话已切换，请刷新页面后重试' } })
  })
  await page.goto('/#feedback')
  await register(page)
  const dialog = page.getByRole('dialog', { name: entryName })
  await expect(dialog.getByText(previous.text, { exact: true })).toBeVisible()
  const session = await (await page.request.get('/api/me')).json()
  await dialog.getByLabel('留言内容', { exact: true }).fill('切换期间的提交')
  await dialog.getByRole('button', { name: '提交留言' }).click()
  expect(guards).toEqual([session.id, session.id])
  await expect(dialog.getByText(previous.text, { exact: true })).toHaveCount(0)
  await expect(dialog.getByRole('textbox')).toHaveCount(0)
  await expect(dialog.getByRole('button', { name: '刷新页面' })).toBeVisible()
})
