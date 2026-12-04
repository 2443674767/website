// Point FLIGHT_TEST_URL at the local Vite server. Model responses use the real Blender exports.
import assert from 'node:assert/strict'
import test from 'node:test'
import { createRequire } from 'node:module'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const base = process.env.FLIGHT_TEST_URL
const require = createRequire(new URL('../../../../tcp_comm/package.json', import.meta.url))

test('signed flight assets, launch gate, keyboard, touch, cockpit and exit', {skip:!base}, async () => {
    const models = JSON.parse(await readFile(new URL('../../model-files.json', import.meta.url)))
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome', args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        for(const mobile of [false, true]) {
            const page = await browser.newPage({viewport:mobile ? {width:390,height:780} : {width:1040,height:660}, hasTouch:mobile, isMobile:mobile})
            const errors = [], requested = []
            page.on('pageerror', error => errors.push(error.message))
            await page.route('**/flight-fixture', route => route.fulfill({contentType:'text/html', body:`<!doctype html><meta name="viewport" content="width=device-width, initial-scale=1"><style>*{box-sizing:border-box}body{margin:0}canvas{width:100vw;height:100dvh;display:block}</style><canvas></canvas>`}))
            await page.route('**/api/assets', route => route.fulfill({json:{version:'fixture'}}))
            await page.route('**/api/releases/fixture/models?*', route => {
                requested.push(...new URL(route.request().url()).searchParams.getAll('name'))
                return route.fulfill({json:{urls:Object.fromEntries(requested.map(name => [name,'https://zhangyuan.click/website/fixture/' + name]))}})
            })
            await page.route('**/website/fixture/*', route => {
                const name = new URL(route.request().url()).pathname.split('/').pop()
                return route.fulfill({path:fileURLToPath(new URL('../../static/' + models[name], import.meta.url))})
            })
            await page.routeWebSocket('**/api/world/ws?*', ws => ws.close())
            await page.route('**/api/world/player?*', route => route.fulfill({json:{self:{id:'test',name:'测试'},peers:[]}}))
            await page.route('**/chat/api/map/**', route => route.fulfill({json:{}}))
            await page.goto(new URL('flight-fixture',base).href)
            const progress = await page.evaluate(async () => {
                const {loadFlight} = await import('/flight/flight.js')
                const levels = []
                window.flightTest = await loadFlight({canvas:document.querySelector('canvas'),map:{id:'b'.repeat(32), name:'群岛飞行场', account:null},onProgress:value => levels.push(value)})
                return levels
            })
            assert.deepEqual(requested, ['skyIslands','skyDrone'])
            assert.equal(progress.at(-1), 1)
            assert.equal(await page.locator('.flight-hud').count(), 0)
            await page.evaluate(() => window.flightTest.start())
            const hud = page.getByRole('region',{name:'飞行控制台'})
            await hud.waitFor()
            await page.waitForFunction(() => Number(document.querySelector('[data-alt]').textContent) >= 6)
            assert.equal(await page.getByRole('region',{name:'地图频道与语音'}).isVisible(),false)
            const choose = hud.getByRole('button', {name:/选择飞行目的地/})
            assert.equal(await choose.count(), 1, 'pilots can discover the available destinations')
            assert.equal(await hud.getByRole('button', {name:/^进入/}).count(), 0)
            await choose.click()
            const routes = page.getByRole('dialog', {name:'选择飞行目的地'})
            assert.equal(await routes.locator('[data-destination]').count(), 13)
            await routes.getByRole('button', {name:'白玉京·联系展区'}).click()
            assert.match(await choose.innerText(), /白玉京·联系展区/)
            await choose.click()
            await routes.getByRole('button', {name:'最近的岛'}).click()
            if(process.env.FLIGHT_SCREENSHOT_DIR) await page.screenshot({path:process.env.FLIGHT_SCREENSHOT_DIR + '/flight-' + (mobile?'touch':'desktop') + '.png'})
            if(mobile) {
                await page.locator('.flight-lift [aria-label="上升"]').waitFor()
                const btn = await page.locator('.flight-lift [aria-label="上升"]').boundingBox()
                const cdp = await page.context().newCDPSession(page)
                await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:btn.x+btn.width/2,y:btn.y+btn.height/2}]})
                await page.waitForFunction(() => Number(document.querySelector('[data-alt]').textContent) >= 10)
                await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]})
            } else {
                // A mouse-selected route returns the keyboard to flying.
                await page.keyboard.down('Space')
                await page.waitForFunction(() => Number(document.querySelector('[data-alt]').textContent) >= 10, null, {timeout:8000})
                await page.keyboard.up('Space')
                await page.keyboard.down('w')
                await page.waitForFunction(() => Number(document.querySelector('[data-speed]').textContent) > 7)
                await page.keyboard.up('w')
                await page.keyboard.down('d')
                await page.waitForFunction(() => document.querySelector('[data-bearing]').textContent.startsWith('东北'))
                await page.keyboard.up('d')
                await page.keyboard.press('r')
                await page.waitForFunction(() => document.querySelector('[data-bearing]').textContent.includes('000') && Number(document.querySelector('[data-alt]').textContent) === 5)
            }
            await hud.getByRole('button',{name:'操控',exact:true}).click()
            await hud.getByRole('button',{name:'回到起飞点'}).click()
            await page.waitForFunction(() => Number(document.querySelector('[data-alt]').textContent) === 5)
            await page.route(url => url.pathname === '/', route => route.fulfill({contentType:'text/html',body:'选地图'}))
            if(mobile) {
                const stick = await page.locator('.flight-stick').boundingBox()
                const cdp = await page.context().newCDPSession(page)
                await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:stick.x+stick.width/2,y:stick.y+stick.height*.16}]})
                const enter = hud.getByRole('button', {name:'进入起点广场'})
                await enter.waitFor({timeout:10000})
                await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]})
                assert.equal(new URL(page.url()).pathname, '/flight-fixture')
                await Promise.all([
                    page.waitForURL(url => url.pathname === '/' && url.searchParams.get('landmark') === 'intro', {timeout:5000}),
                    enter.tap()
                ])
                assert.equal(new URL(page.url()).search, '?map=default&landmark=intro')
            } else {
                await hud.getByRole('button',{name:'返回选图'}).click()
            }
            assert.equal(new URL(page.url()).pathname, '/')
            assert.deepEqual(errors,[])
            await page.close()
        }
    } finally { await browser.close() }
})

test('keyboard entry rechecks live proximity and carries the pilot nickname', {skip:!base}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome'})
    try {
        const page = await browser.newPage()
        await page.route('**/flight-controls', route => route.fulfill({contentType:'text/html', body:'<!doctype html><body></body>'}))
        await page.route('**/chat/', route => route.fulfill({contentType:'text/html', body:'聊天室'}))
        await page.goto(new URL('flight-controls',base).href)
        await page.evaluate(async () => {
            const {createFlightControls} = await import('/flight/controls.js')
            const {FlightMotion} = await import('/flight/motion.js')
            const {Vector3} = await import('/@id/three')
            const position = new Vector3(15, 6, -12)
            const motion = new FlightMotion(position)
            const hud = createFlightControls({map:{}, reset:() => motion.reset(), motion,
                destinations:[{id:'chat', label:'聊天室', position}], getNickname:() => '试飞员'})
            hud.display()
            // The aircraft can leave the radius between instrument refreshes.
            window.readFlightInput = () => hud.read()
            window.moveAircraft = height => { motion.position.y = height }
        })
        const enter = page.getByRole('button', {name:'进入聊天室'})
        await enter.waitFor()
        await page.evaluate(() => window.moveAircraft(26))
        await enter.press('Enter')
        assert.equal(new URL(page.url()).pathname, '/flight-controls')
        assert.equal(await enter.isVisible(), false)
        await page.evaluate(() => window.moveAircraft(6))
        await page.getByRole('button', {name:/选择飞行目的地/}).press('Enter')
        await page.getByRole('button', {name:'聊天室', exact:true}).press('Enter')
        await page.keyboard.down('Space')
        assert.equal(await page.evaluate(() => window.readFlightInput().lift), 1)
        await page.keyboard.up('Space')
        await enter.press('Enter')
        const url = new URL(page.url())
        assert.equal(url.pathname, '/chat/')
        assert.equal(new URLSearchParams(url.hash.slice(1)).get('map_nickname'), '试飞员')
    } finally { await browser.close() }
})
