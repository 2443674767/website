import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { once } from 'node:events'
import { createServer } from 'node:http'

const api = '/api/webmaster/ai/conversations'
const history = { id: 12, title: '留言搜索', created_at: '2026-12-02T00:00:00Z' }

async function openAI(page, password = '') {
  await page.goto('/#feedback')
  await page.getByRole('button', { name: '注册账号', exact: true }).click()
  await page.getByLabel('用户名', { exact: true }).fill('需求' + randomUUID().slice(0, 8))
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '注册并进入', exact: true }).click()
  const dialog = page.locator('dialog.feedback-dialog')
  await dialog.getByRole('button', { name: '源大侠的小助理', exact: true }).click()
  return dialog
}

test('switch off keeps private history readable and ordinary feedback usable', async ({ page }) => {
  await page.route('**/api/webmaster/messages', route => route.fulfill({ json: { history_scope: 'session', messages: [] } }))
  await page.route('**' + api + '?mode=general', route => route.fulfill({ json: { enabled: false, history_scope: 'session', conversations: [] } }))
  await page.route('**' + api, route => route.fulfill({ json: { enabled: false, history_scope: 'session', conversations: [history] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: [
    { id: 21, client_id: 'abc', user_text: '搜索自己的留言', assistant_text: '支持按日期筛选', status: 'completed' },
  ] } }))
  const dialog = await openAI(page)
  await expect(page.getByRole('dialog', { name: '源大侠的小助理', exact: true })).toBeVisible({ timeout: 2000 })
  await expect(dialog.locator('.direct-message:not(.own) .direct-meta')).toHaveText('源大侠的小助理')
  await expect(dialog.getByText(/实时 AI 对话已关闭/)).toBeVisible()
  await expect(dialog.getByText(/当前登录会话/)).toBeVisible()
  await expect(dialog.getByText('支持按日期筛选', { exact: true })).toBeVisible()
  await expect(dialog.getByRole('button', { name: '新建对话' })).toBeEnabled()
  await dialog.getByRole('button', { name: '新建对话' }).click()
  await dialog.getByLabel('需求内容').fill('想法')
  await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toBeEnabled()
  await dialog.getByRole('button', { name: '普通对话', exact:true }).click()
  await expect(dialog.getByText(/你可以查看历史对话/)).toBeVisible()
  await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toHaveCount(0)
  await dialog.getByRole('button', { name: '普通留言' }).click()
  await expect(dialog).toHaveAccessibleName('给站长留言')
  await expect(dialog.getByLabel('留言内容')).toBeVisible()
})

test('a streamed turn renders text before completion and uses the same conversation for follow-ups', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 600 })
  const attempts = [], guards = []
  let release
  const gate = new Promise(resolve => { release = resolve })
  const fixture = createServer(async (req, res) => {
    res.setHeader('Access-Control-Allow-Origin', req.headers.origin || '*')
    res.setHeader('Access-Control-Allow-Headers', 'content-type,x-expected-session')
    res.setHeader('Access-Control-Allow-Methods', 'POST,OPTIONS')
    if (req.method === 'OPTIONS') return res.writeHead(204).end()
    guards.push(req.headers['x-expected-session'])
    const chunks = []
    for await (const chunk of req) chunks.push(chunk)
    attempts.push(JSON.parse(Buffer.concat(chunks)))
    const id = 20 + attempts.length
    res.writeHead(200, { 'Content-Type': 'application/x-ndjson' })
    res.write(JSON.stringify({ type: 'start', turn_id: id }) + '\n')
    if (attempts.length === 1) {
      const line = Buffer.from(JSON.stringify({ type: 'delta', text: '<b>先梳理使用场景</b>' }) + '\n')
      const split = line.indexOf(Buffer.from('先')) + 1
      res.write(line.subarray(0, split))
      res.write(line.subarray(split))
      await gate
    }
    res.end(JSON.stringify({ type: 'delta', text: '列出验收步骤' }) + '\n' + JSON.stringify({ type: 'done', turn_id: id }) + '\n')
  })
  fixture.listen(0, '127.0.0.1')
  await once(fixture, 'listening')
  try {
    await page.route('**' + api, route => route.fulfill({ json: route.request().method() === 'POST'
      ? { ...history, title: '需求较长时仍可在手机屏幕中选择对话并查看完整的回复' } : { enabled: true, history_scope: 'session', conversations: [] } }))
    await page.route('**' + api + '/12/turns', route => route.fulfill({ status: 307, headers: { location: 'http://127.0.0.1:' + fixture.address().port + '/turns' } }))
    const dialog = await openAI(page)
    const box = dialog.getByLabel('需求内容')
    await box.fill('我想搜索自己的留言')
    await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
    await expect(dialog.getByText('<b>先梳理使用场景</b>', { exact: true })).toBeVisible()
    await expect(dialog.locator('b')).toHaveCount(0)
    expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
    await expect(dialog.getByRole('button', { name: '停止回答' })).toBeVisible()
    release()
    await expect(dialog.getByText('<b>先梳理使用场景</b>列出验收步骤', { exact: true })).toBeVisible()
    await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toBeInViewport({ ratio: 1, timeout: 1500 })
    await box.fill('继续细化')
    await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
    await expect(dialog.getByText('列出验收步骤', { exact: true })).toBeVisible()
    expect(attempts.map(a => a.text)).toEqual(['我想搜索自己的留言', '继续细化'])
    expect(new Set(attempts.map(a => a.client_id)).size).toBe(2)
    for (const attempt of attempts) expect(Object.keys(attempt).sort()).toEqual(['client_id', 'text'])
    const session = await (await page.request.get('/api/me')).json()
    expect(guards).toEqual([session.id, session.id])
  } finally {
    release()
    await new Promise(resolve => fixture.close(resolve))
  }
})

test('unknown turn delivery retries its request ID, then a server switch blocks the next turn', async ({ page }) => {
  const sent = []
  await page.route('**' + api + '?mode=general', route => route.fulfill({ json: { enabled: true, history_scope: 'account', conversations: [history] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: [] } }))
  await page.route('**' + api + '/12/turns', route => {
    sent.push(route.request().postDataJSON())
    if (sent.length === 1) return route.abort()
    if (sent.length === 2) return route.fulfill({ contentType: 'application/x-ndjson', body:
      '{"type":"start","turn_id":28}\n{"type":"delta","text":"可以优先做日期筛选"}\n{"type":"done","turn_id":28}\n' })
    return route.fulfill({ status: 403, json: { code: 'ai_disabled', error: '实时 AI 对话已关闭' } })
  })
  const dialog = await openAI(page, randomUUID())
  await dialog.getByRole('button',{name:'普通对话',exact:true}).click()
  const box = dialog.getByLabel('聊天内容')
  await box.fill('查找上周的留言')
  await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
  await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toBeEnabled()
  await expect(box).toHaveValue('查找上周的留言')
  await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
  await expect(dialog.getByText('可以优先做日期筛选')).toBeVisible()
  expect(sent[0]).toEqual(sent[1])
  await box.fill('导出结果')
  await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
  await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toHaveCount(0)
  await expect(dialog.getByText(/你可以查看历史对话/)).toBeVisible()
})

test('switching away stops an in-flight answer and stale sessions clear private text', async ({ page }) => {
  const second = { ...history, id: 10, title: '其他需求' }
  let release
  const gate = new Promise(resolve => { release = resolve })
  await page.route('**' + api, route => route.fulfill({ json: { enabled: true, history_scope: 'session', conversations: [history, second] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: [] } }))
  await page.route('**' + api + '/10', route => route.fulfill({ json: { conversation: second, turns: [
    { id: 1, client_id: 'existing', user_text: '原会话记录', assistant_text: '原会话回答', status: 'completed' },
  ] } }))
  await page.route('**' + api + '/12/turns', async route => {
    await gate
    return route.fulfill({ contentType: 'application/x-ndjson', body: '{"type":"start","turn_id":9}\n{"type":"delta","text":"旧窗口回答"}\n{"type":"done","turn_id":9}\n' })
  })
  await page.route('**' + api + '/10/turns', route => route.fulfill({ status: 409, json: { code: 'session_changed', error: '登录会话已切换' } }))
  const dialog = await openAI(page)
  await dialog.getByLabel('需求内容').fill('第一份需求')
  const start = page.waitForRequest(request => request.url().endsWith('/12/turns'))
  await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
  await start
  try {
    await dialog.getByLabel('我的对话').selectOption('10')
    await expect(dialog.getByText('原会话回答')).toBeVisible()
  } finally {
    release()
  }
  await expect(dialog.getByText('旧窗口回答')).toHaveCount(0)
  await dialog.getByLabel('需求内容').fill('临时草稿')
  await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
  await expect(dialog.getByRole('button', { name: '刷新页面' })).toBeVisible()
  await expect(dialog.getByText('原会话回答')).toHaveCount(0)
  await expect(dialog.getByRole('textbox')).toHaveCount(0)
})

test('real model remembers a private project across turns and continues after reload', async ({ page, browser }) => {
  test.skip(process.env.TEST_REAL_AI !== '1', '需要已开启开关的独立 PostgreSQL 和真实模型桥接')
  test.setTimeout(300000)
  await page.setViewportSize({ width: 390, height: 844 })
  const password = randomUUID()
  const dialog = await openAI(page, password)
  const name = 'SITE-' + randomUUID().slice(0, 6).toUpperCase()
  const box = dialog.getByLabel('需求内容')
  const responses = dialog.locator('.direct-message:not(.own) p')
  const send = dialog.getByRole('button', { name: '发送给源大侠的小助理' })
  const lengths = await dialog.evaluateHandle(node => {
    const samples = new Set()
    const observer = new MutationObserver(() => {
      const answer = node.querySelector('.direct-message:not(.own) p')
      if (answer?.textContent && node.querySelector('#ai-prompt')?.disabled) samples.add(answer.textContent.length)
    })
    observer.observe(node, { subtree: true, childList: true, characterData: true })
    return { samples, observer }
  })
  await box.fill('我的网站功能需求代号是 ' + name + '。请用一句话确认这个代号。')
  await send.click()
  await expect(responses.first()).toContainText(name, { timeout: 130000 })
  await expect(box).toBeEnabled({ timeout: 130000 })
  const increments = await lengths.evaluate(({ samples, observer }) => { observer.disconnect(); return samples.size })
  expect(increments, 'Chrome should render more than one partial model answer').toBeGreaterThan(1)
  expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await box.fill('刚才我给需求起的代号是什么？请只回复完整代号。')
  await send.click()
  await expect(responses.nth(1)).toContainText(name, { timeout: 130000 })
  await expect(box).toBeEnabled({ timeout: 130000 })
  await page.reload()
  await expect(responses.nth(1)).toContainText(name)
  await box.fill('再确认一次，前面提到的需求代号是什么？只写代号。')
  await send.click()
  await expect(responses.nth(2)).toContainText(name, { timeout: 130000 })
  await expect(box).toBeEnabled({ timeout: 130000 })
  await expect(dialog.getByRole('button', { name: '交给 AI 开发' })).toHaveCount(0)
  const me = await (await page.request.get('/api/me')).json()
  const other = await browser.newContext()
  try {
    const tab = await other.newPage()
    await tab.goto('/#feedback')
    await tab.getByLabel('用户名', { exact: true }).fill(me.username)
    await tab.getByLabel('密码', { exact: true }).fill(password)
    await tab.getByRole('button', { name: '登录并进入' }).click()
    const secondDialog = tab.locator('dialog.feedback-dialog')
    await secondDialog.getByRole('button', { name: '源大侠的小助理', exact: true }).click()
    await expect(secondDialog.locator('.direct-message:not(.own) p').nth(1)).toContainText(name)
  } finally {
    await other.close()
  }
})

test('real passwordless browser sessions have separate private AI histories on the same account', async ({ page, browser }) => {
  test.skip(process.env.TEST_REAL_AI !== '1', '需要已开启开关的独立 PostgreSQL')
  const dialog = await openAI(page)
  const me = await (await page.request.get('/api/me')).json()
  const title = '当前会话需求-' + randomUUID().slice(0, 8)
  const item = await page.request.post(api, { data: { title, client_id: randomUUID() }, headers: { 'X-Expected-Session': me.id } })
  expect(item.status()).toBe(201)
  const record = await item.json()
  await dialog.getByRole('button', { name: '普通留言' }).click()
  await dialog.getByRole('button', { name: '源大侠的小助理', exact: true }).click()
  await expect(dialog.getByRole('combobox')).toHaveValue(String(record.id))
  await expect(dialog.getByText(/当前登录会话/)).toBeVisible()
  const other = await browser.newContext()
  try {
    const tab = await other.newPage()
    await tab.goto('/#feedback')
    await tab.getByLabel('用户名', { exact: true }).fill(me.username)
    await tab.getByRole('button', { name: '登录并进入' }).click()
    const otherDialog = tab.locator('dialog.feedback-dialog')
    await otherDialog.getByRole('button', { name: '源大侠的小助理', exact: true }).click()
    await expect(otherDialog.getByLabel('需求内容')).toBeVisible()
    await expect(otherDialog.getByText(title)).toHaveCount(0)
    expect((await tab.request.get(api + '/' + record.id)).status()).toBe(404)
  } finally {
    await other.close()
  }
})

test('an active answer can be stopped after a switch update and partial history stays readable', async ({ page }) => {
  let enabled = true, release, clientID
  const gate = new Promise(resolve => { release = resolve })
  await page.route('**' + api, route => route.fulfill({ json: { enabled, history_scope: 'session', conversations: [history] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: clientID
    ? [{ id: 1, client_id: clientID, user_text: '讨论范围', assistant_text: '先明确目标', status: 'failed' }] : [] } }))
  await page.route('**' + api + '/12/turns', async route => {
    clientID = route.request().postDataJSON().client_id
    await gate
    return route.abort()
  })
  const dialog = await openAI(page)
  try {
    await dialog.getByLabel('需求内容').fill('讨论范围')
    const start = page.waitForRequest(request => request.url().endsWith('/12/turns'))
    await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
    await start
    enabled = false
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(dialog.getByText(/实时 AI 对话已关闭/)).toBeVisible()
    await dialog.getByRole('button', { name: '停止回答' }).click({ timeout: 3000 })
    await expect(dialog.getByText('先明确目标')).toBeVisible()
    await expect(dialog.getByText('这次回答未完成。')).toBeVisible()
  } finally {
    release()
  }
})

test('administrator switch on the real service blocks a general conversation turn and keeps its conversation and the ordinary queue usable', async ({ page, request }) => {
  const control = process.env.TEST_AI_CONTROL_URL
  const token = process.env.AI_CONTROL_TOKEN
  test.skip(!control || !token, '需要独立测试服务的开关管理凭证')
  const settings = control + '/internal/ai/settings'
  const headers = { Authorization: 'Bearer ' + token }
  const initial = await request.get(settings, { headers })
  expect(initial.status()).toBe(200)
  const previous = (await initial.json()).enabled
  async function toggle(enabled) {
    const result = await request.put(settings, { headers, data: { enabled } })
    expect(result.status()).toBe(200)
    expect((await result.json()).enabled).toBe(enabled)
  }
  try {
    await toggle(true)
    const dialog = await openAI(page, randomUUID())
    const me = await (await page.request.get('/api/me')).json()
    const sessionHeader = { 'X-Expected-Session': me.id }
    const conversation = await page.request.post(api, {
      headers: sessionHeader, data: { client_id: randomUUID(), title: '可回看的对话', mode:'general' },
    })
    expect(conversation.status()).toBe(201)
    const id = (await conversation.json()).id
    await dialog.getByRole('button', { name: '普通留言' }).click()
    await dialog.getByRole('button', { name: '源大侠的小助理', exact: true }).click()
    await dialog.getByRole('button', {name:'普通对话',exact:true}).click()
    await expect(dialog.getByLabel('我的对话')).toHaveValue(String(id))
    await toggle(false)
    await dialog.getByLabel('聊天内容').fill('服务端开关验证')
    await dialog.getByRole('button', { name: '发送给源大侠的小助理' }).click()
    await expect(dialog.getByText(/你可以查看历史对话/)).toBeVisible()
    await expect(dialog.getByRole('button', { name: '发送给源大侠的小助理' })).toHaveCount(0)
    expect((await page.request.get(api + '/' + id, { headers: sessionHeader })).status()).toBe(200)
    await dialog.getByRole('button', { name: '普通留言' }).click()
    await dialog.getByLabel('留言内容').fill('关闭 AI 时提交的普通留言')
    await dialog.getByRole('button', { name: '提交留言' }).click()
    await expect(dialog.getByText(/已提交留言 #/)).toBeVisible()
  } finally {
    await toggle(previous)
  }
})

test('reopening the panel restores the selected history and earlier turns can be read', async ({ page }) => {
  const old = { ...history, id: 4, title: '之前讨论的入口' }
  const turn = n => ({ id: n, client_id: 'id-' + n, user_text: '提问 ' + n, assistant_text: '答复 ' + n, status: 'completed' })
  await page.route('**' + api, route => route.fulfill({ json: { enabled: true, history_scope: 'account', conversations: [history, old] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: [] } }))
  await page.route('**' + api + '/4', route => route.fulfill({ json: { conversation: old, turns: [turn(2)], next: 2 } }))
  await page.route('**' + api + '/4?before=2', route => route.fulfill({ json: { conversation: old, turns: [turn(1)], next: 0 } }))
  const dialog = await openAI(page)
  await dialog.getByLabel('我的对话').selectOption('4')
  await expect(dialog.getByText('答复 2')).toBeVisible()
  await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  await page.getByRole('button', { name: '给站长留言', exact: true }).click()
  await expect(dialog.getByLabel('我的对话')).toHaveValue('4')
  await dialog.getByRole('button', { name: '查看更早的记录' }).click()
  await expect(dialog.locator('.direct-message:not(.own) p')).toHaveText(['答复 1', '答复 2'])
  await expect(dialog.getByRole('button', { name: '查看更早的记录' })).toHaveCount(0)
})

test('ordinary and development conversations keep separate histories and new drafts', async ({ page }) => {
  const general = { id: 17, title: '问候', mode: 'general' }
  await page.route('**' + api, route => route.fulfill({ json: { enabled: true, history_scope: 'session', conversations: [history] } }))
  await page.route('**' + api + '?mode=general', route => route.fulfill({ json: { enabled: true, history_scope: 'session', conversations: [general] } }))
  await page.route('**' + api + '/12', route => route.fulfill({ json: { conversation: history, turns: [] } }))
  await page.route('**' + api + '/17', route => route.fulfill({ json: { conversation: general, turns: [] } }))
  const dialog = await openAI(page)
  await expect(dialog.getByLabel('我的对话')).toHaveValue('12')
  await dialog.getByLabel('需求内容').fill('不要跨模式展示的私密草稿')
  await dialog.getByRole('button', { name: '普通对话', exact: true }).click({timeout: 3000})
  await expect(dialog.getByLabel('我的对话')).toHaveValue('17')
  await expect(dialog.getByRole('textbox')).toBeEmpty()
  await expect(dialog.getByRole('option', { name: '留言搜索' })).toHaveCount(0)
  await dialog.getByRole('button', { name: '开发对话', exact: true }).click()
  await expect(dialog.getByLabel('我的对话')).toHaveValue('12')
  await expect(dialog.getByRole('link', { name: '查看需求书架' })).toHaveAttribute('href', '/#requirements')
})

test('development deep link shows administrator receipts without passing approval text to the model', async ({ page }) => {
  let approvals = 0
  const turns = []
  await page.route('**' + api, route => route.fulfill({ json: { enabled: true, history_scope: 'browser', conversations: [] } }))
  await page.route('**' + api + '/*/turns', route => {
    turns.push(route.request().postDataJSON().text)
    return route.abort()
  })
  await page.route('**/api/blog/admin/ai/requirements/12/approve', route => {
    approvals++
    return route.fulfill(approvals === 1 ? { status: 401, json: {} } : { status: 201, json: { id: 7 } })
  })
  await page.goto('/?assistant=development#feedback')
  await page.getByRole('button', { name: '游客进入', exact: true }).click()
  await page.getByLabel('你的昵称').fill('地图访客')
  await page.getByRole('button', { name: '进入聊天室', exact: true }).click()
  const dialog = page.locator('dialog.feedback-dialog')
  await expect(dialog.getByRole('button', { name: '开发对话', exact: true })).toHaveAttribute('aria-pressed', 'true')
  const box = dialog.getByLabel('需求内容')
  await box.fill('开始开发 #12')
  const send = dialog.getByRole('button', { name: '发送给源大侠的小助理' })
  await send.click()
  await expect(dialog.getByRole('status').filter({ hasText: '站长操作' })).toContainText('登录')
  await send.click()
  await expect(dialog.getByRole('status').filter({ hasText: '站长操作' })).toContainText('#7')
  expect(turns).toEqual([])
})

test('a browser guest submits and queries a real public requirement without a model', async ({ page, request }) => {
  const control = process.env.TEST_AI_CONTROL_URL, token = process.env.AI_CONTROL_TOKEN
  test.skip(!control || !token || !process.env.DATABASE_URL, '需要独立测试 PostgreSQL 和开关')
  const settings = control + '/internal/ai/settings', headers = { Authorization: 'Bearer ' + token }
  const before = await (await request.get(settings, { headers })).json()
  const toggle = enabled => request.put(settings, { headers, data: { enabled } })
  try {
    expect((await toggle(true)).ok()).toBe(true)
    await page.goto('/?assistant=development#feedback')
    await page.getByRole('button', { name: '游客进入', exact: true }).click()
    await page.getByLabel('你的昵称').fill('书架访客')
    await page.getByRole('button', { name: '进入聊天室', exact: true }).click()
    const dialog = page.locator('dialog.feedback-dialog'), box = dialog.getByLabel('需求内容')
    const send = dialog.getByRole('button', { name: '发送给源大侠的小助理' })
    const title = '测试地图入口 ' + randomUUID().slice(0, 8)
    await box.fill('提交需求 ' + title)
    await send.click()
    const answers = dialog.locator('.direct-message:not(.own) p')
    await expect(answers.first()).toContainText('待确认')
    const rid = (await answers.first().textContent()).match(/#(\d+)/)[1]
    await box.fill('查询进度 #' + rid)
    await send.click()
    await expect(answers.nth(1)).toContainText(title)
    await page.reload()
    await expect(answers.nth(1)).toContainText('#' + rid)
    await dialog.getByRole('button', { name: '普通对话', exact: true }).click()
    await expect(dialog.getByLabel('聊天内容')).toBeVisible()
    await expect(dialog.getByText(title, {exact: false})).toHaveCount(0)
  } finally { await toggle(before.enabled) }
})

test('new development link automatically enters as a guest and opens a blank discussion', async ({ page }) => {
  let conversations = [history], created = 0
  const own = { id: 29, title: '新的讨论', mode:'development' }, turns = []
  await page.route('**' + api, route => {
    if (route.request().method() === 'POST') {
      expect(route.request().postDataJSON().mode).toBe('development')
      created++
      conversations = [own,...conversations]
      return route.fulfill({json:own})
    }
    return route.fulfill({json:{enabled:true,history_scope:'browser',conversations}})
  })
  await page.route('**' + api + '/29', route => route.fulfill({json:{conversation:own, turns}}))
  await page.route('**' + api + '/29/turns', route => {
    const { text,client_id } = route.request().postDataJSON()
    turns.push({id:1,client_id,user_text:text,assistant_text:'收到新想法',status:'completed'})
    return route.fulfill({contentType:'application/x-ndjson',body:'{"type":"start","turn_id":1}\n{"type":"delta","text":"收到新想法"}\n{"type":"done","turn_id":1}\n'})
  })
  await page.goto('/#development')
  const dialog = page.locator('dialog.feedback-dialog')
  await expect(dialog.getByLabel('需求内容')).toBeVisible({timeout:3000})
  await dialog.getByLabel('需求内容').fill('新的讨论')
  await dialog.getByRole('button',{name:'发送给源大侠的小助理'}).click()
  await expect(dialog.getByText('收到新想法',{exact:true})).toBeVisible()
  expect(created).toBe(1)
  await page.reload()
  await expect(dialog.getByText('收到新想法',{exact:true})).toBeVisible()
  await expect(page).toHaveURL(/#development$/)
})

test('a signed-in visitor resumes the right requirement on refresh and browser back', async ({page}) => {
  const dialog = await openAI(page,randomUUID()), sent = []
  const me = await (await page.request.get('/api/me')).json()
  await page.route('**'+api,route=>route.fulfill({json:{enabled:true,history_scope:'account',conversations:[history]}}))
  await page.route('**/api/ai/requirements/*/conversation', route => {
    const requirement=route.request().url().split('/').at(-2)
    expect(route.request().postDataJSON()).toEqual({})
    expect(route.request().headers()['x-expected-session']).toBe(me.id)
    if(requirement==='99')return route.fulfill({status:404,json:{error:'找不到该需求'}})
    return route.fulfill({json:{id:100+Number(requirement)}})
  })
  await page.route('**'+api+'/*',route=>{
    const id=Number(route.request().url().split('/').at(-1)), title='历史讨论 '+id
    return route.fulfill({json:{conversation:{id,title,mode:'development'},turns:[{id:1,client_id:'old',user_text:title,assistant_text:'回复 '+id,status:'completed'}]}})
  })
  await page.route('**'+api+'/*/turns',route=>{
    sent.push([route.request().url().split('/').at(-2),route.request().postDataJSON().text])
    return route.fulfill({contentType:'application/x-ndjson',body:'{"type":"start","turn_id":2}\n{"type":"delta","text":"继续沟通成功"}\n{"type":"done","turn_id":2}\n'})
  })
  await page.goto('/#development/12')
  await expect(dialog.getByText('回复 112',{exact:true})).toBeVisible({timeout:3000})
  await page.goto('/#development/17')
  await expect(dialog.getByText('回复 117',{exact:true})).toBeVisible()
  await page.goBack()
  await expect(dialog.getByText('回复 112',{exact:true})).toBeVisible()
  await page.reload()
  await expect(dialog.getByText('回复 112',{exact:true})).toBeVisible()
  await dialog.getByLabel('需求内容').fill('继续说明')
  await dialog.getByRole('button',{name:'发送给源大侠的小助理'}).click()
  await expect(dialog.getByText('继续沟通成功',{exact:true})).toBeVisible()
  await expect(dialog.getByRole('heading')).toContainText('需求 #12')
  await dialog.getByLabel('需求内容').fill('查询进度')
  await dialog.getByRole('button',{name:'发送给源大侠的小助理'}).click()
  await expect(dialog.getByLabel('需求内容')).toBeEmpty()
  expect(sent).toEqual([['112','继续说明'],['112','查询进度 #12']])
  await page.goto('/#development/99')
  await expect(dialog.getByText('找不到该需求',{exact:false})).toBeVisible()
  await expect(dialog.getByRole('button',{name:'发送给源大侠的小助理'})).toHaveCount(0)
})

test('with inference disabled a real requirement reopens its author’s private dialogue and gives a new reader their own conversation', async ({ page, browser, request }) => {
  const control = process.env.TEST_AI_CONTROL_URL, token = process.env.AI_CONTROL_TOKEN
  test.skip(!control || !token || !process.env.DATABASE_URL, '需要独立测试 PostgreSQL 和开关')
  const headers = { Authorization: 'Bearer ' + token }, settings = control + '/internal/ai/settings'
  const enabled = (await (await request.get(settings, { headers })).json()).enabled
  const reader = await browser.newContext()
  async function send(tab,text) {
    const dialog=tab.locator('dialog.feedback-dialog')
    await dialog.getByLabel('需求内容').fill(text)
    await dialog.getByRole('button',{name:'发送给源大侠的小助理'}).click()
    await expect(dialog.getByLabel('需求内容')).toBeEmpty()
  }
  try {
    expect((await request.put(settings,{headers,data:{enabled:false}})).ok()).toBe(true)
    await page.goto('/#development')
    const title='书架沟通 '+randomUUID().slice(0,8)
    await expect(page.getByText(/仍可记录想法、提交需求和查询进度/)).toBeVisible({timeout:3000})
    await send(page,title)
    await send(page,'提交需求')
    const receipt = page.locator('.direct-message:not(.own) p').last()
    await expect(receipt).toContainText(title)
    const rid=(await receipt.textContent()).match(/#(\d+)/)[1]
    const privateQuestion='查询进度 #987654321'
    await send(page, privateQuestion)
    await send(page,'提交需求 同段历史里的第二条需求')
    await page.goto('/#development/'+rid)
    await expect(page.getByText(privateQuestion,{exact:true})).toBeVisible()
    await send(page,'查询进度')
    await expect(page.locator('.direct-message:not(.own) p').last()).toContainText(title)
    await page.reload()
    await expect(page.getByText(privateQuestion,{exact:true})).toBeVisible()
    const tab=await reader.newPage()
    await tab.goto('/#development/'+rid)
    await expect(tab.locator('.direct-message:not(.own) p').first()).toContainText(title)
    await expect(tab.getByText(privateQuestion,{exact:true})).toHaveCount(0)
    await send(tab,'查询进度 #'+rid)
    await tab.reload()
    await expect(tab.locator('.direct-message:not(.own) p')).toHaveCount(2)
    await expect(tab.getByText(privateQuestion,{exact:true})).toHaveCount(0)
  } finally {
    await reader.close()
    await request.put(settings,{headers,data:{enabled}})
  }
})
