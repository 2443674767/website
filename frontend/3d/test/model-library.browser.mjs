// Start Vite and pass its /model-library/ URL as MODEL_LIBRARY_TEST_URL.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { createServer } from 'node:http'
import { once } from 'node:events'

const url = process.env.MODEL_LIBRARY_TEST_URL
const account = {id:'fixture', username:'测试车手'}
const requirePlaywright = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))

test('mobile creator previews a draft, saves, publishes, and filters community models', { skip: !url }, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({ channel: 'chrome', args: ['--enable-unsafe-swiftshader'] })
    try {
        const page = await browser.newPage({ viewport: { width: 375, height: 812 } })
        page.setDefaultTimeout(6000)
        const publicModel = { id: 'c', name: '公共方块', kind: 'box', width: 2, length: 2, height: 1, public: true, owned: false }
        const saved = { id: 's', name: '小跳台', kind: 'ramp', width: 3.5, length: 8, height: 2, public: false, owned: true }
        const models = [publicModel]
        let failFirstLoad = true
        await page.route('**/api/world/build-models', route => {
            if (route.request().method() === 'POST') {
                models.push(saved)
                return route.fulfill({ status: 201, json: saved })
            }
            if (failFirstLoad) {
                failFirstLoad = false
                return route.fulfill({ status: 503, json: { error: '暂时无法读取' } })
            }
            return route.fulfill({ json: { account,models } })
        })
        await page.route('**/api/world/build-models/s', route => {
            if (route.request().method() === 'PATCH') Object.assign(saved, route.request().postDataJSON())
            return route.fulfill({ json: saved })
        })
        await page.route('**/chat/api/me', route => route.fulfill({json:{account_id:'fixture'}}))
        await page.goto(url)
        await page.getByRole('button', {name:'重新加载'}).click()
        await page.getByLabel('模型名称').fill('小跳台')
        await page.getByLabel('宽度').fill('3.5')
        await page.getByLabel('进深').fill('8')
        await page.getByLabel('高度').fill('2')
        await page.locator('canvas[aria-label*="3.5 × 8 × 2"]').waitFor({state:'visible'})
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
        await page.getByRole('button', {name:'保存到我的模型'}).click()
        const mine = page.getByRole('article').filter({hasText:'小跳台'})
        await mine.getByRole('button', {name:'公开模型'}).click()
        await mine.getByRole('button', {name:'取消公开'}).waitFor()
        await page.getByRole('button', {name:'公开模型库'}).click()
        const other = page.getByRole('article').filter({hasText:'公共方块'})
        await other.waitFor()
        assert.equal(await other.getByRole('button', {name:/公开/}).count(), 0)
        await mine.getByRole('button', {name:'取消公开'}).click()
        await mine.waitFor({state:'detached'})
        await page.getByRole('button', {name:'上传 GLB'}).click()
        await page.getByLabel('GLB 文件').setInputFiles({ name: '太大.glb', mimeType: 'model/gltf-binary', buffer: Buffer.from('glTF') })
        await page.locator('#file').evaluate(input => { Object.defineProperty(input.files[0], 'size', {value: 500_000_001}) })
        await page.getByRole('button', {name:'保存到我的模型'}).click()
        await page.locator('#edit-status').filter({hasText:'500 MB'}).waitFor()
    } finally {
        await browser.close()
    }
})

test('an expired ownership cookie is renewed before retrying the rejected save', { skip: !url }, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({channel: 'chrome', args: ['--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        page.setDefaultTimeout(3500)
        let expires = true
        await page.route('**/api/world/build-models', route => {
            if (route.request().method() === 'GET') {
                return route.fulfill({json: {account, models: []}, headers: {'Set-Cookie': 'testowner=current; Path=/'}})
            }
            const cookies = route.request().headers().cookie || ''
            if (expires || !cookies.includes('testowner=current')) {
                expires = false
                return route.fulfill({status: 428, json: {error: '需要刷新目录'}, headers: {'Set-Cookie': 'testowner=; Max-Age=0; Path=/'}})
            }
            return route.fulfill({status: 201, json: {id: 'm', name: '曲面', kind: 'cylinder', width: 4, length: 6, height: 2, owned: true, public: false}})
        })
        await page.route('**/chat/api/me', route => route.fulfill({json:{account_id:'fixture'}}))
        await page.goto(url)
        await page.getByRole('button', {name: '圆柱'}).click()
        await page.getByLabel('模型名称').fill('曲面')
        await page.getByRole('button', {name: '保存到我的模型'}).click()
        await page.getByRole('article').filter({hasText: '曲面'}).waitFor()
    } finally { await browser.close() }
})

test('anonymous visitors can browse models and sign in to save their work', {skip: !url}, async () => {
    const {chromium} = requirePlaywright('playwright')
    const browser = await chromium.launch({channel:'chrome',args:['--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await page.route('**/chat/api/me', route => route.fulfill({status:401}))
        await page.route('**/api/world/build-models', route => route.fulfill({json:{account:null,models:[]}}))
        await page.goto(url)
        await page.getByRole('button',{name:'登录 / 注册'}).click()
        assert.equal(await page.getByRole('button',{name:'保存到我的模型'}).isDisabled(),true)
        assert.equal(await page.getByLabel('用户名').isVisible(),true)
        assert.equal(await page.getByRole('button',{name:'公开模型库'}).getAttribute('aria-pressed'),'true')
    } finally { await browser.close() }
})

async function openTestOrigin(page, server) {
    // Serve the app from the test origin while taking its modules from Vite.
    await page.route(location => !location.pathname.startsWith('/api/'), async route => {
        const asset = new URL(route.request().url())
        const upstream = new URL(asset.pathname + asset.search, url)
        await route.fulfill({response: await route.fetch({url:upstream.href})})
    })
    await page.route('**/chat/api/me', route => route.fulfill({json:{account_id:'fixture'}}))
    await page.goto('http://127.0.0.1:' + server.address().port + '/model-library/')
}

test('a 500 MB GLB reports transfer and server validation, then saves after an ownership refresh', {skip: !url}, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({channel: 'chrome', args: ['--enable-unsafe-swiftshader']})
    let uploads = 0, reads = 0
    // A fulfilled Playwright route never sends bytes over HTTP. Use a real
    // endpoint here so Chromium itself emits its native XHR upload events.
    const server = createServer(async (request, response) => {
        response.setHeader('Content-Type', 'application/json')
        if (request.method === 'GET') {
            reads++
            return response.end(JSON.stringify({account, models: []}))
        }
        request.resume()
        await once(request, 'end')
        if (++uploads === 1) {
            response.statusCode = 428
            return response.end(JSON.stringify({error:'需要刷新目录'}))
        }
        response.statusCode = 201
        response.end(JSON.stringify({id:'g', name:'边界模型', kind:'glb', owned:true}))
    })
    server.listen(0, '127.0.0.1')
    await once(server, 'listening')
    try {
        const page = await browser.newPage()
        page.setDefaultTimeout(4500)
        await openTestOrigin(page, server)
        await page.getByRole('button', {name: '上传 GLB'}).click()
        await page.getByLabel('GLB 文件').setInputFiles({name:'边界模型.glb', mimeType:'model/gltf-binary', buffer:Buffer.from('glTF')})
        // The browser uploads a real File. Only its reported size is overridden for the UI boundary.
        await page.locator('#file').evaluate(input => {
            Object.defineProperty(input.files[0], 'size', {value: 500_000_000})
            window.uploadMessages = []
            const status = document.getElementById('edit-status')
            new MutationObserver(() => window.uploadMessages.push(status.textContent)).observe(status, {childList:true})
        })
        await page.getByRole('button', {name:'保存到我的模型'}).click()
        await page.getByRole('article').filter({hasText:'边界模型'}).waitFor()
        const feedback = await page.evaluate(() => window.uploadMessages)
        assert.ok(feedback.some(message => message.includes('上传')), String(feedback))
        assert.ok(feedback.some(message => message.includes('校验')), String(feedback))
        assert.equal(uploads, 2)
        assert.equal(reads, 2)
    } finally {
        await browser.close()
        server.close()
    }
})

test('a rejected GLB leaves the precise server limit and selected file available', {skip: !url}, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({channel: 'chrome', args: ['--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await page.route('**/chat/api/me', route => route.fulfill({json:{account_id:'fixture'}}))
        const detail = '模型包含 4,000,001 个顶点，最多支持 4,000,000 个。'
        await page.route('**/api/world/build-models', route => route.request().method() === 'GET'
            ? route.fulfill({json: {account, models: []}})
            : route.fulfill({status: 400, json: {error: detail}}))
        await page.goto(url)
        await page.getByRole('button', {name: '上传 GLB'}).click()
        const input = page.getByLabel('GLB 文件')
        await input.setInputFiles({name:'山谷.glb', mimeType:'model/gltf-binary', buffer:Buffer.from('glTF')})
        await page.getByRole('button', {name:'保存到我的模型'}).click()
        await page.getByText(detail, {exact:true}).waitFor({timeout:5000})
        assert.equal(await input.evaluate(field => field.files[0].name), '山谷.glb')
        assert.equal(await page.getByRole('button', {name:'保存到我的模型'}).isEnabled(), true)
    } finally { await browser.close() }
})

test('closing a preview aborts the in-flight GLB download', {skip: !url}, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({channel: 'chrome', args: ['--enable-unsafe-swiftshader']})
    const filePath = '/api/world/build-models/large/file'
    const server = createServer((request, response) => {
        if (request.url === filePath) {
            response.writeHead(200, {'Content-Type':'model/gltf-binary', 'Content-Length':'500000000'})
            response.write('glTF')
            return
        }
        response.setHeader('Content-Type', 'application/json')
        response.end(JSON.stringify({account, models:[{id:'large', name:'大模型', kind:'glb', owned:true}]}))
    })
    server.listen(0, '127.0.0.1')
    await once(server, 'listening')
    try {
        const page = await browser.newPage()
        await openTestOrigin(page, server)
        const receivedHeaders = page.waitForResponse(response => response.url().endsWith(filePath))
        await page.getByRole('button', {name:'预览', exact:true}).click()
        await receivedHeaders
        const disconnected = page.waitForEvent('requestfailed', {
            predicate: request => request.url().endsWith(filePath), timeout:4000
        })
        await page.getByRole('button', {name:'关闭预览'}).click()
        assert.match((await disconnected).failure().errorText, /ABORTED/)
    } finally {
        await browser.close()
        server.close()
    }
})
