// Run against the local Vite server with BUILD_MAP_URL=http://127.0.0.1:5173/.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import test from 'node:test'

const url = process.env.BUILD_MAP_URL
const model = {id:'fixture-ramp', name:'练车坡', kind:'ramp', width:4, length:8, height:2, public:true}
async function openBuilder(page, enterBuilder = true) {
    if (new URL(url).hostname === '127.0.0.1' || new URL(url).hostname === 'localhost') {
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
    }
    const mine = {id:'a'.repeat(32), name:'练车地图', owned:true, public:false, revision:0}
    let items = [], visit = null
    await page.route('**/api/world/maps', route => route.fulfill({json:{mine, maps:[], visit}}))
    await page.route('**/api/world/maps/mine', route => route.fulfill({json:mine}))
    await page.route('**/api/world/maps/' + mine.id, route => route.fulfill({json:{...mine, items}}))
    await page.route('**/api/world/maps/' + mine.id + '/layout', route => {
        const body = route.request().postDataJSON()
        if (body.revision !== mine.revision) return route.fulfill({status:409})
        items = body.items
        mine.revision++
        return route.fulfill({json:mine})
    })
    await page.route('**/api/world/map-visit', route => {
        visit = route.request().postDataJSON()
        return route.fulfill({json:{lease:'test-lease'}})
    })
    await page.route('**/api/world/build-models', route => route.fulfill({json:{models:[model]}}))
    await page.route('**/api/world/build-models/fixture-ramp', route => route.fulfill({json:model}))
    if (enterBuilder) await page.goto(url + '#build')
    return async () => {
        await page.evaluate(() => window.application.world.buildMode.cloud.flush())
        return structuredClone(items)
    }
}

test('map entry, touch placement, independent axis editing, restoration and deletion', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:320,height:700},hasTouch:true})
        await openBuilder(page)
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

test('build camera orbits and pans, previews and drags a model before saving', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:1280,height:800}})
        const stored = await openBuilder(page)
        const panel = page.getByRole('region',{name:'建造模式'})
        const place = panel.locator('[data-place]')
        await place.waitFor({timeout:30000})
        const pose = () => page.evaluate(() => window.application.camera.instance.position.toArray())
        const drag = async (x,y,dx,dy,button='left') => {
            await page.mouse.move(x,y)
            await page.mouse.down({button})
            await page.mouse.move(x+dx,y+dy,{steps:5})
            await page.mouse.up({button})
        }
        for (const button of ['left','right']) {
            const before = await pose()
            await drag(540,330,65,18,button)
            const after = await pose()
            assert.ok(Math.hypot(...after.map((v,i) => v-before[i])) > .25, button+' drag moves the camera')
        }
        await page.mouse.move(520,360)
        await place.click()
        await page.mouse.move(520,360)
        const ghostPosition = () => page.evaluate(() => window.application.world.buildMode.ghost?.position.toArray())
        await page.waitForFunction(() => window.application.world.buildMode.ghost?.visible)
        const first = await ghostPosition()
        await page.mouse.move(560,405)
        const second = await ghostPosition()
        assert.notDeepEqual(second,first)
        assert.equal((await stored()).length,0)
        await page.mouse.click(560,405)
        await panel.getByLabel('位置 X',{exact:true}).waitFor()
        const [item] = await stored()
        assert.ok(Math.hypot(...item.position.map((n,i) => n-second[i])) < .03)
        const pick = await page.evaluate(id => {
            const visual=window.application.world.buildMode.layout.objects.get(id).visual
            const pos=visual.position.clone()
            pos.z += .8
            pos.project(window.application.camera.instance)
            return [(pos.x+1)*innerWidth/2,(1-pos.y)*innerHeight/2]
        },item.id)
        await page.mouse.move(...pick)
        await page.mouse.down()
        await page.mouse.move(pick[0]+95,pick[1]-30,{steps:5})
        assert.ok(await ghostPosition())
        assert.deepEqual((await stored())[0],item)
        await page.mouse.up()
        const [moved] = await stored()
        assert.equal(moved.id,item.id)
        assert.notDeepEqual(moved.position,item.position)
        assert.deepEqual(moved.rotation,item.rotation)
        await place.click()
        await page.keyboard.press('Escape')
        assert.equal(await panel.isVisible(),true)
        assert.equal(await ghostPosition(),undefined)
        assert.deepEqual(await stored(),[moved])
        await panel.getByRole('button',{name:'完成搭建'}).click()
        assert.equal(await panel.isVisible(),false)
    } finally { await browser.close() }
})

test('cancelling a pending placement leaves no instance and touch camera gestures never place one', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:800,height:650},hasTouch:true})
        await openBuilder(page)
        const place = page.locator('[data-place]')
        await place.click()
        await page.waitForFunction(() => window.application.world.buildMode.ghost?.visible)
        const cdp = await page.context().newCDPSession(page)
        const touch = (type,touchPoints) => cdp.send('Input.dispatchTouchEvent',{type,touchPoints})
        const distance = () => page.evaluate(() => window.application.camera.buildOrbit.getDistance())
        const before = await distance()
        await touch('touchStart',[{x:180,y:270,id:1},{x:280,y:270,id:2}])
        await touch('touchMove',[{x:150,y:290,id:1},{x:310,y:290,id:2}])
        await touch('touchEnd',[])
        assert.ok(Math.abs(await distance()-before) > 1)
        assert.equal(await page.evaluate(() => window.application.world.buildMode.layout.items.size),0)
        let notify, resume
        const requested = new Promise(resolve => { notify = resolve })
        const gate = new Promise(resolve => { resume = resolve })
        await page.route('**/api/world/build-models/fixture-ramp', async route => {
            notify()
            await gate
            await route.fulfill({json:model}).catch(() => {})
        })
        await page.touchscreen.tap(220,300)
        await requested
        await page.getByRole('button',{name:'完成搭建'}).click()
        resume()
        await page.getByRole('button',{name:'建造模式',exact:true}).click()
        await page.getByRole('button',{name:'放置模型'}).click()
        await page.waitForFunction(() => window.application.world.buildMode.ghost?.visible)
        const state = await page.evaluate(() => {
            const layout = window.application.world.buildMode.layout
            return [layout.items.size, layout.objects.size, [...layout.assets.values()][0].refs]
        })
        assert.deepEqual(state,[0,0,1])
    } finally { await browser.close() }
})

test('a visitor can switch away while a public map is still loading a model', {skip:!url, timeout:60000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    let release
    try {
        const page = await browser.newPage()
        await openBuilder(page, false)
        const guest = {id:'b'.repeat(32), owned:false, public:true, revision:1, name:'访客试车场'}
        await page.route('**/api/world/maps', route => route.fulfill({json:{maps:[guest], mine:null, visit:null}}))
        await page.route('**/api/world/maps/' + guest.id, route => route.fulfill({json:{...guest, items:[
            {id:'surface', modelId:model.id, name:model.name, position:[4,0,0], rotation:[0,0,0], scale:[1,1,1], fixed:true}
        ]}}))
        const loading = page.waitForRequest('**/api/world/build-models/fixture-ramp?map_id=*', {timeout:45000})
        const gate = new Promise(resolve => { release = resolve })
        await page.route('**/api/world/build-models/fixture-ramp?map_id=*',async route => {
            await gate
            await route.fulfill({json:model}).catch(() => {})
        })
        await page.goto(url + '?map=' + guest.id)
        await loading
        await page.locator('.map-shortcuts [aria-haspopup=dialog]').click()
        await page.locator('#map-destination').selectOption('default')
        await page.getByRole('button',{name:'进入地图'}).click()
        await page.waitForFunction(() => window.application?.world?.buildMode?.mapId === 'default')
        assert.equal(await page.evaluate(() => window.application.world.buildMode.layout.items.size),0)
    } finally { release?.(); await browser.close() }
})
