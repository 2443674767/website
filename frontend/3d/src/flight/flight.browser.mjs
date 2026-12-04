// Point FLIGHT_TEST_URL at the local Vite server. Model responses use the real Blender exports.
import assert from 'node:assert/strict'
import test from 'node:test'
import { createRequire } from 'node:module'
import { readFile, stat } from 'node:fs/promises'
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
            const errors = [], requested = [], transferred = []
            page.on('pageerror', error => errors.push(error.message))
            await page.route('**/flight-fixture', route => route.fulfill({contentType:'text/html', body:`<!doctype html><meta name="viewport" content="width=device-width, initial-scale=1"><style>*{box-sizing:border-box}body{margin:0}canvas{width:100vw;height:100dvh;display:block}</style><canvas></canvas>`}))
            await page.route('**/api/assets', route => route.fulfill({json:{version:'fixture'}}))
            await page.route('**/api/releases/fixture/models?*', route => {
                requested.push(...new URL(route.request().url()).searchParams.getAll('name'))
                return route.fulfill({json:{urls:Object.fromEntries(requested.map(name => [name,'https://zhangyuan.click/website/fixture/' + name]))}})
            })
            await page.route('**/website/fixture/*', route => {
                const name = new URL(route.request().url()).pathname.split('/').pop()
                transferred.push(name)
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
            const launch = ['skyDrone','skyFlightOverview','skyChunkLaunchCay','skyChunkIntro'].sort()
            assert.deepEqual([...requested].sort(), launch)
            assert.deepEqual([...transferred].sort(), launch)
            const sizes = await Promise.all(transferred.map(name => stat(new URL('../../static/' + models[name], import.meta.url))))
            assert.ok(sizes.reduce((sum,file) => sum + file.size, 0) < 500_000)
            assert.equal(progress.at(-1), 1)
            assert.equal(await page.locator('.flight-hud').count(), 0)
            await page.evaluate(() => window.flightTest.start())
            const hud = page.getByRole('region',{name:'飞行控制台'})
            await hud.waitFor()
            await page.waitForFunction(() => Number(document.querySelector('[data-alt]').textContent) >= 6)
            assert.equal(await page.getByRole('region',{name:'地图频道与语音'}).isVisible(),false)
            assert.deepEqual([...transferred].sort(), launch, 'hovering does not fetch distant sectors')
            const choose = hud.getByRole('button', {name:/选择飞行目的地/})
            assert.equal(await choose.count(), 1, 'pilots can discover the available destinations')
            assert.equal(await hud.getByRole('button', {name:/^进入/}).count(), 0)
            const view = hud.getByRole('button', {name:/切换视角/})
            for(const mode of ['第一人称', '俯视', '跟随']) {
                if(mobile) await view.tap()
                else await page.keyboard.press('v')
                assert.match(await view.innerText(),new RegExp(mode))
            }
            assert.deepEqual([...transferred].sort(),launch)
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
                await enter.tap()
                const visit = page.getByRole('dialog', {name:'起点广场'})
                await visit.getByText('飞行手册', {exact:true}).waitFor()
                await page.keyboard.press('v')
                assert.match(await hud.locator('[data-view]').textContent(),/跟随/)
                assert.equal(new URL(page.url()).pathname, '/flight-fixture')
                await visit.getByRole('button', {name:'继续飞行',exact:true}).tap()
                await enter.waitFor()
            }
            await hud.getByRole('button',{name:'返回选图'}).click()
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
        await page.route('**/chat/flight/**', route => route.fulfill({contentType:'text/html', body:'聊天室'}))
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
        const frame = page.getByRole('dialog', {name:'聊天室'}).locator('iframe')
        await frame.waitFor()
        const url = new URL(await frame.getAttribute('src'),page.url())
        assert.equal(new URL(page.url()).pathname,'/flight-controls')
        assert.equal(url.pathname, '/chat/flight/')
        assert.equal(new URLSearchParams(url.hash.slice(1)).get('map_nickname'), '试飞员')
    } finally { await browser.close() }
})

test('the plaza sets a flight route and embedded annual exhibits return to their own panel', {skip:!base}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome'})
    try {
        const page = await browser.newPage()
        page.setDefaultTimeout(10000)
        await page.route('**/square-fixture',route => route.fulfill({contentType:'text/html',body:'<!doctype html><body></body>'}))
        await page.route('**/work/2026work.html',route => route.fulfill({contentType:'text/html',body:'<!doctype html><meta charset="utf-8"><a href="https://zhangyuan.click/">前往 3D 展区</a><a href="#timeline">年度目录</a>'}))
        await page.goto(new URL('/square-fixture',base).href)
        await page.evaluate(async () => {
            const {createFlightControls} = await import('/flight/controls.js')
            const {FlightMotion} = await import('/flight/motion.js')
            const {Vector3} = await import('/@id/three')
            const motion = new FlightMotion(new Vector3())
            const destinations = [{id:'crossroads',label:'中央广场',position:new Vector3()}, {id:'projects',label:'项目画板',position:new Vector3(40,0,0)}]
            const hud = createFlightControls({map:{}, motion, destinations})
            hud.display()
            window.arrive = () => { motion.position.copy(destinations[1].position); hud.display() }
        })
        await page.getByRole('button',{name:'进入中央广场'}).click()
        await page.getByRole('button',{name:'导航至项目画板'}).click()
        assert.match(await page.locator('[data-choose]').innerText(), /目的地 · 项目画板/)
        await page.evaluate(() => window.arrive())
        await page.getByRole('button',{name:'进入项目画板'}).click()
        await page.getByRole('button',{name:'2026 技术回顾',exact:true}).click()
        await page.getByRole('button',{name:'打开年度总结'}).click()
        const frame = page.frameLocator('.flight-visit iframe')
        await frame.getByText('年度目录').click()
        await frame.getByText('返回项目画板').click()
        assert.equal(await page.locator('.flight-visit iframe').count(),0)
        await page.getByRole('button',{name:'继续飞行'}).click()
        assert.equal(new URL(page.url()).pathname,'/square-fixture')
        assert.equal(await page.getByRole('button',{name:'进入项目画板'}).isVisible(),true)
    } finally { await browser.close() }
})

test('flight music plays on takeoff, remembers silence and stops on exit', {skip:!base}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome'})
    try {
        const page = await browser.newPage({viewport:{width:640,height:320}, hasTouch:true, isMobile:true})
        await page.route('**/music-fixture', route => route.fulfill({contentType:'text/html', body:'<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/flight/flight.css"><button id="start">开始飞行</button>'}))
        for(const firstFlight of [true, false]) {
            await page.goto(new URL('music-fixture',base).href)
            await page.evaluate(async () => {
                const {createFlightControls} = await import('/flight/controls.js')
                document.querySelector('#start').onclick = () => {
                    window.hud = createFlightControls({map:{}, destinations:[], motion:{}, reset(){}})
                }
            })
            assert.equal(await page.locator('audio').count(),0)
            await page.locator('#start').click()
            const audio = page.locator('.flight-hud audio')
            assert.equal(await audio.count(),1,'takeoff mounts one soundtrack')
            const button = page.getByRole('button',{name:'飞行配乐《流水》'})
            assert.equal(await button.count(),1)
            if(firstFlight) {
                await page.waitForFunction(() => document.querySelector('audio').currentTime > 0)
                assert.equal(await audio.evaluate(el => el.loop && el.volume > 0 && el.volume < 1),true)
                assert.equal(await button.getAttribute('aria-pressed'),'true')
                assert.equal(await audio.evaluate(el => new URL(el.currentSrc).pathname.endsWith('/sounds/flight/liu-shui.mp3')),true)
                const help = page.getByRole('button',{name:'操控'})
                await help.click()
                const credits = page.locator('.flight-music-credit')
                assert.equal(await credits.isVisible(),true)
                assert.match(await credits.innerText(),/Charlie Huang.*2006/s)
                assert.equal(await credits.getByRole('link',{name:'原录音'}).getAttribute('href'),'https://commons.wikimedia.org/wiki/File:Liu_Shui.ogg')
                const license = credits.getByRole('link',{name:'CC BY-SA 3.0'})
                assert.equal(await license.getAttribute('href'),'https://creativecommons.org/licenses/by-sa/3.0/')
                await license.tap({trial:true})
                await help.click()
                await audio.evaluate(el => { el.currentTime = el.duration - 0.15 })
                await page.waitForFunction(() => {
                    const el = document.querySelector('audio')
                    return !el.seeking && !el.paused && el.currentTime < 2
                })
                await button.click()
                assert.equal(await audio.evaluate(el => el.paused),true)
            } else {
                assert.equal(await audio.evaluate(el => el.paused),true)
                assert.equal(await button.getAttribute('aria-pressed'),'false')
                await button.click()
                await page.waitForFunction(() => document.querySelector('audio').currentTime > 0)
            }
            const stopped = await audio.evaluate(el => {
                window.hud.dispose()
                return el.paused && !el.isConnected
            })
            assert.equal(stopped,true)
        }
    } finally { await browser.close() }
})
