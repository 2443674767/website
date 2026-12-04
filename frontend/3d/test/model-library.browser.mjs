// Start Vite and pass its /model-library/ URL as MODEL_LIBRARY_TEST_URL.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'

const url = process.env.MODEL_LIBRARY_TEST_URL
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
            return route.fulfill({ json: { models } })
        })
        await page.route('**/api/world/build-models/s', route => {
            if (route.request().method() === 'PATCH') Object.assign(saved, route.request().postDataJSON())
            return route.fulfill({ json: saved })
        })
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
        await page.getByLabel('GLB 文件').setInputFiles({ name: '太大.glb', mimeType: 'model/gltf-binary', buffer: Buffer.alloc(8388609) })
        await page.getByRole('button', {name:'保存到我的模型'}).click()
        await page.getByRole('status').filter({hasText:'8 MiB'}).first().waitFor()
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
                return route.fulfill({json: {models: []}, headers: {'Set-Cookie': 'testowner=current; Path=/'}})
            }
            const cookies = route.request().headers().cookie || ''
            if (expires || !cookies.includes('testowner=current')) {
                expires = false
                return route.fulfill({status: 428, json: {error: '需要刷新目录'}, headers: {'Set-Cookie': 'testowner=; Max-Age=0; Path=/'}})
            }
            return route.fulfill({status: 201, json: {id: 'm', name: '曲面', kind: 'cylinder', width: 4, length: 6, height: 2, owned: true, public: false}})
        })
        await page.goto(url)
        await page.getByRole('button', {name: '圆柱'}).click()
        await page.getByLabel('模型名称').fill('曲面')
        await page.getByRole('button', {name: '保存到我的模型'}).click()
        await page.getByRole('article').filter({hasText: '曲面'}).waitFor()
    } finally { await browser.close() }
})

test('two new tabs retain the same visitor identity on first catalog load', { skip: !url }, async () => {
    const { chromium } = requirePlaywright('playwright')
    const browser = await chromium.launch({channel: 'chrome', args: ['--enable-unsafe-swiftshader']})
    try {
        const context = await browser.newContext()
        let issued = 0
        await context.route('**/api/world/build-models', async route => {
            const cookie = await route.request().headerValue('cookie')
            const headers = {}
            if (!cookie?.includes('firstowner=')) {
                const id = ++issued
                await new Promise(resolve => setTimeout(resolve, 300))
                headers['Set-Cookie'] = 'firstowner=' + id + '; Path=/; HttpOnly'
            }
            return route.fulfill({json: {models: []}, headers})
        })
        const pages = await Promise.all([context.newPage(), context.newPage()])
        await Promise.all(pages.map(page => page.goto(url)))
        await Promise.all(pages.map(page => page.getByText('你还没有保存模型。', {exact: false}).waitFor()))
        assert.equal(issued, 1)
    } finally { await browser.close() }
})
