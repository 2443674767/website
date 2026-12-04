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
    await page.route('**/chat/api/me', route => route.fulfill({json:{account_id:'fixture'}}))
    await page.route('**/api/blog/admin/session', route => route.fulfill({status:401}))
    await page.route('**/api/world/maps/default', route => route.fulfill({json:{id:'default',name:'默认地图',items:[],nativeTransforms:[],revision:0,generation:0}}))
    const mine = {id:'a'.repeat(32), name:'练车地图', owned:true, public:false, revision:0}
    let items = [], visit = null
    await page.route('**/api/world/maps', route => route.fulfill({json:{mine, account:{id:'fixture',username:'测试车手'}, ownedMaps:[mine], maps:[], visit}}))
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
        await page.getByRole('button',{name:'加载所选地图'}).click()
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await page.waitForFunction(() => window.application.world.buildMode?.layout.objects.size === 1)
        assert.equal(await panel.isVisible(), false)
        await page.getByRole('button',{name:'建造模式',exact:true}).click()
        await panel.getByLabel('已放置模型').selectOption({index:1})
        assert.equal(await x.inputValue(), '9.5')
        assert.equal(await size.inputValue(), '1.5')
        await panel.getByRole('button',{name:'删除实例'}).click()
        assert.equal(await page.evaluate(() => window.application.world.buildMode.layout.objects.size),0)
        await panel.getByRole('button',{name:'完成搭建'}).click()
        await page.getByRole('link',{name:'返回选图',exact:true}).click()
        await page.getByRole('heading',{name:'选择地图'}).waitFor()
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
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await loading
        await page.locator('.map-shortcuts [aria-haspopup=dialog]').click()
        await page.locator('#map-destination').selectOption('default')
        await page.getByRole('button',{name:'进入地图'}).click()
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await page.waitForFunction(() => window.application?.world?.buildMode?.mapId === 'default')
        assert.equal(await page.evaluate(() => window.application.world.buildMode.layout.items.size),0)
    } finally { release?.(); await browser.close() }
})

test('the webmaster can move a native building and ramps with their collision; visitors restore the saved scene', {skip:!url, timeout:120000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:1200,height:800}})
        await openBuilder(page, false)
        let admin = true
        const seed = JSON.parse(await readFile(new URL('../../../server/native_map_seed.json',import.meta.url)))
        const map = {id:'default',name:'默认地图',items:[],nativeTransforms:seed,changedNativeIds:[],revision:0,generation:0}
        await page.route('**/api/blog/admin/session', route => route.fulfill(admin ? {json:{}} : {status:401}))
        await page.route('**/api/world/maps/default', route => route.fulfill({json:map}))
        await page.route('**/api/blog/admin/ai/default-map/layout', route => {
            const data = route.request().postDataJSON()
            assert.equal(data.revision, map.revision)
            const poses = new Map(data.nativeTransforms.map(t => [t.id,t]))
            map.nativeTransforms = seed.map(t => poses.get(t.id) || t)
            map.changedNativeIds = map.nativeTransforms.filter((t,i) => JSON.stringify(t.position) !== JSON.stringify(seed[i].position)).map(t => t.id)
            map.revision++
            return route.fulfill({json:map})
        })
        await page.goto(url + '?map=default#build')
        const panel = page.locator('#map-build-panel')
        const select = panel.locator('#build-instance')
        await select.selectOption('requirements-building-1')
        const x = panel.getByLabel('位置 X',{exact:true})
        const state = id => page.evaluate(id => {
            const e = window.application.world.nativeScenery.entries.get(id)
            return [e.visuals[0].position.x, e.bodies[0].position.x, e.areas[0]?.position.x]
        }, id)
        const original = await state('requirements-building-1')
        await x.fill(String(original[0] + 4))
        await x.press('Tab')
        const updated = await state('requirements-building-1')
        for (const [i,n] of original.entries()) assert.ok(Math.abs(updated[i]-n-4)<1e-6)
        await select.selectOption('playground-ramp-east-1')
        const ramp = await state('playground-ramp-east-1')
        await x.fill(String(ramp[0] + 3))
        await x.press('Tab')
        assert.ok(Math.abs((await state('playground-ramp-east-1'))[1]-ramp[1]-3)<1e-6)
        await page.evaluate(() => window.application.world.buildMode.cloud.flush())
        assert.deepEqual(new Set(map.changedNativeIds), new Set(['requirements-building-1','playground-ramp-east-1']))
        await panel.getByRole('button',{name:'恢复原位'}).click()
        await page.waitForFunction(() => window.application.world.buildMode.status.textContent === '已恢复原位。')
        assert.ok(Math.abs((await state('playground-ramp-east-1'))[0] - ramp[0]) < 1e-6)
        assert.deepEqual(map.changedNativeIds, ['requirements-building-1'])
        assert.equal(await select.locator('option[value="crossroads-sign-1"]').count(), 1)
        admin = false
        await page.goto(url + '?map=default')
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await page.waitForFunction(() => window.application?.world?.buildMode?.mapId === 'default')
        assert.deepEqual(await state('requirements-building-1'), updated)
        assert.equal(await page.evaluate(() => window.application.world.buildMode.nativeEditable),false)
    } finally { await browser.close() }
})

test('administrator copies a public layout from the directory, while a visitor can only drive it', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const source = {id:'b'.repeat(32),name:'公开坡道试驾场',owned:false,public:true}
        const ramp = {id:'one',modelId:model.id,name:'试驾坡',fixed:true,position:[3,4,0],rotation:[0,0,0],scale:[1,1,1]}
        let selected = {id:'default',name:'默认地图',public:true,generation:0,revision:2,items:[],nativeTransforms:[]}
        let published = true
        async function open(admin) {
            const page = await browser.newPage()
            await openBuilder(page,false)
            await page.route('**/api/blog/admin/session',r=>r.fulfill(admin ? {json:{username:'admin'}} : {status:401}))
            await page.route('**/api/world/maps',r=>r.fulfill({json:{mine:null,ownedMaps:[],maps:published?[source]:[],visit:null,account:null}}))
            await page.route('**/api/world/maps/default',r=>r.fulfill({json:selected}))
            await page.route('**/api/world/build-models/fixture-ramp?*',r=>r.fulfill({json:model}))
            await page.route('**/api/blog/admin/ai/default-map/copy',r=>{
                assert.ok(admin)
                assert.deepEqual(r.request().postDataJSON(),{mapId:source.id,revision:2})
                selected = {...selected,revision:3,generation:1,items:[structuredClone(ramp)]}
                return r.fulfill({json:selected})
            })
            await page.goto(url+'?map=default#maps')
            await page.locator('.map-directory[open]').waitFor()
            return page
        }
        const admin = await open(true)
        await admin.locator('#map-destination').selectOption(source.id)
        await admin.getByRole('button',{name:'设为全站默认地图'}).click()
        await admin.getByRole('button',{name:'确认替换'}).click()
        await admin.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await admin.waitForFunction(()=>window.application?.world?.buildMode?.layout.objects.has('one'))
        published = false
        const visitor = await open(false)
        assert.equal(await visitor.getByRole('button',{name:'设为全站默认地图'}).isVisible(),false)
        assert.equal(await visitor.locator('#map-destination option').count(),1)
        assert.equal(await visitor.evaluate(()=>window.application.world.buildMode.layout.items.get('one').name),'试驾坡')
        await visitor.getByRole('button',{name:'关闭',exact:true}).click()
        await visitor.getByRole('button',{name:'建造模式',exact:true}).click()
        await visitor.getByRole('button',{name:'登录 / 注册'}).waitFor()
        assert.equal(await visitor.locator('#map-build-panel').isVisible(),false)
    } finally { await browser.close() }
})

test('claiming just an old checkpoint restores its map without saving the starting position first', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page,false)
        const source = {id:'c'.repeat(32),name:'旧停车所在的公开图',public:true,owned:false}
        const checkpoint = {mapId:source.id,position:[12,-7,1.8],quaternion:[0,0,0,1]}
        let claimed = false, prematureWrites = 0
        await page.route('**/api/world/maps',r=>r.fulfill({json:{account:{id:'test',username:'测试车手'},mine:null,ownedMaps:[],maps:[source],
            visit:claimed ? checkpoint : null, legacy:claimed ? null : {visit:true,map:false,models:0}}}))
        await page.route('**/api/world/map-visit',r=>{
            if (!claimed) prematureWrites++
            return r.fulfill({json:{lease:'fixture'}})
        })
        await page.route('**/api/world/maps/'+source.id,r=>r.fulfill({json:{...source,items:[],nativeTransforms:[],revision:0}}))
        await page.route('**/api/world/maps/claim',r=>{claimed=true;return r.fulfill({json:{mapId:''}})})
        await page.goto(url+'?map=default#maps')
        await page.getByRole('button',{name:'将此浏览器的旧建造归入当前账号'}).click()
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await page.waitForFunction(id=>window.application?.world?.buildMode?.mapId===id,source.id)
        assert.equal(prematureWrites,0)
        assert.deepEqual(await page.evaluate(()=>window.application.world.mapVisits.restoredPose),[...checkpoint.position,...checkpoint.quaternion])
    } finally { await browser.close() }
})

test('home and refresh wait for a visitor choice, load only that world, then offer its controls', {skip:!url,timeout:90000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json',import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:390,height:844},hasTouch:true})
        await openBuilder(page,false)
        const sky = {id:'00000000000000000000000000009701',name:'群岛飞行场',sceneKind:'flight',siteMap:true,public:true}
        const downloads = []
        page.on('request',req=>{
            const address=new URL(req.url())
            if (address.pathname.includes('/models') && address.searchParams.has('name'))
                downloads.push(...address.searchParams.getAll('name'))
        })
        await page.route('**/api/world/maps',r=>r.fulfill({json:{mine:null,ownedMaps:[],siteMaps:[sky],maps:[],visit:null,account:null}}))
        await page.route('**/api/world/maps/'+sky.id,r=>r.fulfill({json:sky}))
        await page.goto(url)
        const island = page.getByRole('button',{name:/无人机飞行.*群岛飞行场/})
        await island.waitFor()
        assert.deepEqual(downloads,[])
        assert.equal(await page.evaluate(()=>Boolean(window.application)),false)
        await island.click()
        const fly = page.getByRole('button',{name:'开始飞行',exact:true})
        await fly.waitFor()
        assert.deepEqual([...new Set(downloads)].sort(),['skyChunkIntro','skyChunkLaunchCay','skyDrone','skyFlightOverview'])
        assert.equal(await page.evaluate(()=>Boolean(window.application)),false)
        await fly.click()
        await page.waitForFunction(()=>document.body.classList.contains('flying-world'))
        const before=downloads.length
        await page.getByRole('button',{name:'返回选图',exact:true}).click()
        await island.waitFor()
        assert.equal(new URL(page.url()).search,'')
        await page.reload()
        await island.waitFor()
        assert.equal(downloads.length,before)
        await page.getByRole('button',{name:/小车驾驶.*小站驾驶地图/}).click()
        await page.getByRole('button',{name:'开始驾驶',exact:true}).click()
        await page.waitForFunction(()=>window.application?.world?.buildMode?.mapId==='default')
        assert.ok(downloads.slice(before).length>0)
        assert.ok(!downloads.slice(before).includes('skyDrone'))
        await page.getByRole('link',{name:'返回选图',exact:true}).click()
        await island.waitFor()
        assert.equal(await page.evaluate(()=>Boolean(window.application)),false)
    } finally {await browser.close()}
})

test('the original in-scene loading screen can be left before the models finish', {skip:!url}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json',import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page,false)
        const sky = {id:'f'.repeat(32),name:'测试群岛',sceneKind:'flight',public:true}
        await page.route('**/api/world/maps', r=>r.fulfill({json:{account:null, ownedMaps:[], maps:[], siteMaps:[sky]}}))
        await page.route('**/api/world/maps/'+sky.id, r=>r.fulfill({json:sky}))
        // Stall signed model resolution so the real WebGL loading frame stays visible.
        await page.route('**/api/releases/*/models?*', () => {})
        await page.goto(url)
        for (const name of [/测试群岛/, /小站驾驶地图/]) {
            const card = page.getByRole('button',{name})
            await Promise.all([page.waitForRequest('**/api/releases/*/models?*'), card.click()])
            await page.waitForFunction(()=>document.querySelector('[data-loading-label]').hidden)
            assert.equal(await page.locator('progress').count(),0)
            assert.equal(await page.locator('[data-start-world]').isVisible(),false)
            assert.equal(await page.locator('#world-launcher').isVisible(),false)
            await page.getByRole('link',{name:'返回选图',exact:true}).click()
            await card.waitFor()
            assert.equal(new URL(page.url()).search,'')
        }
    } finally {await browser.close()}
})

test('a flight arrival loads the real bowling lane and replaces the saved parking spot', {skip:!url,timeout:120000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page, false)
        await page.route('**/api/world/maps', route => route.fulfill({json:{
            maps:[], account:{id:'fixture'}, visit:{mapId:'default',position:[44,55,1],quaternion:[0,0,0,1]}
        }}))
        await page.routeWebSocket('**/api/world/ws?*', ws => ws.close())
        await page.goto(url + '?map=default&landmark=playground&lang=zh')
        await page.waitForFunction(() => window.application?.world.sections?.playground?.bowling.resetArea.isIn, null, {timeout:30000})
        const arrival = await page.evaluate(() => {
            const world = window.application.world
            const {bowling} = world.sections.playground
            const car = world.physics.car.chassis.body
            return {x:car.position.x,y:car.position.y,heading:world.physics.car.worldForward.x,
                ballX:bowling.ball.collision.body.position.x,
                mounted:world.stream.regions.find(r => r.name === 'playground').state,
                url:location.search}
        })
        assert.ok(Math.abs(arrival.x + 23) < 1 && Math.abs(arrival.y + 30) < 1)
        assert.ok(arrival.heading < -.95 && arrival.ballX < arrival.x)
        assert.equal(arrival.mounted,'ready')
        assert.equal(arrival.url,'?map=default&lang=zh')
    } finally { await browser.close() }
})

test('landmark arrivals open the original reading panels and leave easter eggs playable', {skip:!url,timeout:120000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page, false)
        await page.routeWebSocket('**/api/world/ws?*', ws => ws.close())
        for (const [id, tab] of [['blog','博客文章'], ['requirements','需求书架']]) {
            await page.goto(url + '?map=default&landmark=' + id)
            await page.getByRole('button',{name:tab, pressed:true}).waitFor({timeout:30000})
            assert.equal(new URL(page.url()).searchParams.has('landmark'), false)
        }
        await page.goto(url + '?map=default&landmark=wigs')
        await page.waitForFunction(() => window.application?.world.easterEggs?.wigs?.area.isIn, null, {timeout:30000})
        await page.keyboard.press('e')
        await page.waitForFunction(() => window.application.world.easterEggs.wigs.currentWig?.visible, null, {timeout:5000})
        await page.goto(url + '?map=default&landmark=konami')
        await page.waitForFunction(() => window.application?.world.easterEggs?.konamiCode.label && !location.search.includes('landmark'), null, {timeout:30000})
        for (const key of ['ArrowUp','ArrowUp','ArrowDown','ArrowDown','ArrowLeft','ArrowRight','ArrowLeft','ArrowRight','b','a'])
            await page.keyboard.press(key)
        assert.equal(await page.evaluate(() => window.application.world.easterEggs.konamiCode.count),1)
    } finally { await browser.close() }
})

test('guest arrivals reach the original plazas and exhibit entrances after the multiplayer spawn', {skip:!url,timeout:120000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page, false)
        await page.route('**/api/world/maps', route => route.fulfill({json:{maps:[],account:null}}))
        let receivedPose
        await page.routeWebSocket('**/api/world/ws?*', ws => {
            let pose = [0,0,12,0,0,0,1], fresh = true
            ws.onMessage(raw => {
                const input = JSON.parse(raw)
                if (input.pose) pose = input.pose
                if (input.teleport) receivedPose = pose
                ws.send(JSON.stringify({self:{id:'visitor',name:'游客',body:'blue',tire:'gray',pose},
                    spawned:fresh,peers:[],peerCursor:'1',online:1,serverTime:Date.now()}))
                fresh = false
            })
        })
        for (const [id, areaKey] of [
            ['intro',null], ['crossroads',null], ['arcade','arcade-building-1'], ['chat','chat-building-1'],
            ['mountain','mountain-sign'], ['information','information-building-1'], ['projects','projects-exhibit-3']
        ]) {
            receivedPose = null
            await page.goto(url + '?map=default&landmark=' + id)
            await page.waitForFunction(() => window.application?.world.buildMode?.mapId === 'default' &&
                window.application.world.sharedCars.profile && !window.application.world.sharedCars.pendingMove, null, {timeout:30000})
            assert.ok(receivedPose, id + ' sent its arrival after joining')
            if (areaKey) {
                assert.ok(await page.evaluate(key => window.application.world.nativeScenery.entries.get(key).areas[0].isIn, areaKey), id)
            } else {
                assert.ok(Math.abs(receivedPose[0]) < 1 && Math.abs(receivedPose[1] - (id === 'intro' ? 0 : -30)) < 1, id)
            }
        }
    } finally { await browser.close() }
})

test('an elevated shelf moved into the project district waits for its barrier before parking', {skip:!url,timeout:120000}, async () => {
    const require = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))
    const browser = await require('playwright').chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage()
        await openBuilder(page, false)
        await page.routeWebSocket('**/api/world/ws?*', ws => ws.close())
        const placed = {id:'requirements-building-1',position:[50,-28,4],rotation:[0,0,0],scale:[1,1,1]}
        await page.route('**/api/world/maps/default', route => route.fulfill({json:{
            id:'default',name:'默认地图',items:[],nativeTransforms:[placed],changedNativeIds:[placed.id]
        }}))
        let supplyDistrict
        const loading = new Promise(resolve => { supplyDistrict = resolve })
        let requested
        const request = new Promise(resolve => { requested = resolve })
        await page.route('**/api/releases/*/models?*', async route => {
            if (new URL(route.request().url()).searchParams.getAll('name').some(name => name.startsWith('projects'))) {
                requested()
                await loading
            }
            await route.fallback()
        })
        const firstSave = page.waitForRequest(req => req.url().endsWith('/api/world/map-visit') && req.method() === 'PUT', {timeout:45000})
        await page.goto(url + '?map=default&landmark=requirements')
        await request
        assert.equal(await page.evaluate(() => window.application.world.stream.regions.find(r => r.name === 'projects').state), 'loading')
        assert.equal(await page.locator('dialog.blog[open]').count(),0)
        supplyDistrict()
        const parked = (await firstSave).postDataJSON().position
        assert.equal(parked[2],4.8)
        assert.ok(parked[0] > 46 && parked[0] < 54 && parked[1] > -32 && parked[1] < -24)
        await page.getByRole('button',{name:'需求书架',pressed:true}).waitFor({timeout:30000})
        assert.equal(await page.evaluate(() => window.application.world.stream.regions.find(r => r.name === 'projects').state), 'ready')
    } finally { await browser.close() }
})
