// Run against the local Vite server with BUILD_MAP_URL=http://127.0.0.1:5173/.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import test from 'node:test'

const url = process.env.BUILD_MAP_URL
const model = {id:'fixture-ramp', name:'练车坡', kind:'ramp', width:4, length:8, height:2, public:true}
test('map entry, touch placement, independent axis editing, restoration and deletion', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:320,height:700},hasTouch:true})
        const files = JSON.parse(await readFile(new URL('../model-files.json',import.meta.url)))
        await page.route('**/api/assets', route => route.fulfill({json:{version:'fixture'}}))
        await page.route('**/api/releases/*/models?*', async route => {
            const names = new URL(route.request().url()).searchParams.getAll('name')
            await route.fulfill({json:{urls:Object.fromEntries(names.map(n => [n,'https://zhangyuan.click/website/fixture/' + n]))}})
        })
        await page.route('**/website/fixture/*', route => {
            const name = new URL(route.request().url()).pathname.split('/').pop()
            return route.fulfill({path:fileURLToPath(new URL('../static/' + files[name], import.meta.url))})
        })
        await page.route('**/api/world/build-models', route => route.fulfill({json:{models:[model]}}))
        await page.route('**/api/world/build-models/fixture-ramp', route => route.fulfill({json:model}))
        await page.goto(url + '#build')
        const panel = page.getByRole('region',{name:'建造模式'})
        await panel.waitFor({timeout:15000})
        await panel.getByRole('button',{name:'放置模型'}).click()
        await page.touchscreen.tap(150, 310)
        const x = panel.getByRole('spinbutton',{name:'位置 X',exact:true})
        await x.fill('9.5')
        await x.press('Tab')
        const size = panel.getByRole('spinbutton',{name:'缩放 Y',exact:true})
        await size.fill('1.5')
        await size.press('Tab')
        await panel.getByRole('button',{name:'完成搭建'}).click()
        await page.goto(url)
        await page.waitForFunction(() => window.application?.world?.startingScreen?.area?.active)
        await page.evaluate(() => window.application.world.startingScreen.area.interact(false))
        await page.waitForFunction(() => window.application.world.buildMode?.layout.objects.size === 1)
        assert.equal(await panel.isVisible(), false)
        await page.getByRole('button',{name:'建造模式',exact:true}).click()
        await panel.getByLabel('已放置模型').selectOption({index:1})
        assert.equal(await x.inputValue(), '9.5')
        assert.equal(await size.inputValue(), '1.5')
        await panel.getByRole('button',{name:'删除实例'}).click()
        assert.equal(await page.evaluate(() => window.application.world.buildMode.layout.objects.size),0)
    } finally { await browser.close() }
})
