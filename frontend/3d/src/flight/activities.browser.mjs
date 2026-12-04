import assert from 'node:assert/strict'
import {fileURLToPath} from 'node:url'
import test from 'node:test'
import {createRequire} from 'node:module'

const base = process.env.FLIGHT_TEST_URL
const require = createRequire(new URL('../../../../tcp_comm/package.json', import.meta.url))

test('island visitors play bowling, wear a wig, and enter the lemon code with touch and keyboard', {skip: !base}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome'})
    try {
        for(const touch of [true, false]) {
            const page = await browser.newPage({hasTouch:touch, isMobile:touch, viewport:{width:touch?320:1000,height:700}})
            await page.route('**/activity-fixture', r => r.fulfill({contentType:'text/html',body:'<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1"><main></main>'}))
            await page.goto(new URL('/activity-fixture',base).href)
            const available = await page.evaluate(async threeURL => {
                try {
                    const {mountActivity} = await import('/flight/activities.js')
                    const {Group} = await import(threeURL)
                    window.aircraft = new Group()
                    const host = document.querySelector('main')
                    window.enterIsland = id => {
                        window.exitIsland?.abort()
                        window.exitIsland = new AbortController()
                        host.replaceChildren()
                        return mountActivity(id,host,{aircraft,signal:exitIsland.signal})
                    }
                    return true
                } catch(error) { return error.message }
            }, '/@fs'+fileURLToPath(import.meta.resolve('three')))
            assert.equal(available,true,'islands can mount their own activities')
            const activate = async locator => touch ? locator.tap() : locator.click()
            await page.evaluate(() => enterIsland('playground'))
            const aim = page.getByRole('slider',{name:'瞄准位置'})
            await aim.focus()
            await page.keyboard.press('ArrowRight')
            assert.ok(Number(await aim.inputValue())>0)
            if(touch) await activate(page.getByRole('button',{name:'投球'}))
            else await page.keyboard.press('Enter')
            await page.waitForFunction(() => Number(document.querySelector('[data-pin-count]').textContent)<10)
            await activate(page.getByRole('button',{name:'重新摆瓶'}))
            assert.equal(await page.locator('[data-pin-count]').textContent(),'10')
            await page.evaluate(() => enterIsland('wigs'))
            await activate(page.getByRole('button',{name:'换一顶'}))
            const first = await page.locator('[data-wig-name]').innerText()
            assert.ok(await page.evaluate(() => Boolean(aircraft.getObjectByName('FlightWig'))))
            await activate(page.getByRole('button',{name:'换一顶'}))
            assert.notEqual(await page.locator('[data-wig-name]').innerText(),first)
            await page.evaluate(() => enterIsland('konami'))
            for(const key of ['ArrowUp','ArrowUp','ArrowDown','ArrowDown','ArrowLeft','ArrowRight','ArrowLeft','ArrowRight',...(touch?[]:['b','a'])]) {
                if(touch) await activate(page.locator('[data-code="'+key+'"]'))
                else await page.keyboard.press(key)
            }
            await page.locator('[data-lemon]').first().waitFor()
            assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
            await page.close()
        }
    } finally { await browser.close() }
})

const live = process.env.FLIGHT_ACTIVITY_TEST_URL

// This Vite server proxies to a local world API with isolated Postgres/Redis and the chat frontend.
test('two pilots invite, join, drive the mountain course and return to their flight', {skip:!live}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader','--disable-features=LocalNetworkAccessChecks']})
    const guests = [], errors = []
    try {
        for(let i=0;i<2;i++) {
            const page=await browser.newPage({viewport:{width:680,height:520}})
            guests.push(page)
            page.setDefaultTimeout(12000)
            if(process.env.DEBUG_ACTIVITIES) {
                page.on('console',m=>console.log('browser',i,m.type(),m.text()))
                page.on('requestfailed',r=>console.log('failure',i,r.url(),r.failure()))
                page.on('framenavigated',r=>console.log('navigation',i,r.url()))
                page.on('response',r=>{if(r.status()>399) console.log(i,r.status(),r.url())})
            }
            page.on('pageerror',e=>errors.push(e.message))
            await page.route('**/flight-activity-fixture',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><style>dialog{width:85vw}iframe{width:100%;height:76vh}</style><main></main><aside></aside>'}))
            await page.route('**/chat/api/map/**',r=>r.fulfill({json:{}}))
            await page.goto(new URL('/flight-activity-fixture',live).href)
            await page.evaluate(async threeURL=>{
                const {Group}=await import(threeURL)
                const {createFlightRoom}=await import('/flight/flight-room.js')
                const {createIslandVisit}=await import('/flight/islandVisit.js')
                const aircraft=new Group()
                const room=createFlightRoom({map:{id:'00000000000000000000000000009701'},scene:new Group(),
                    createDrone:()=>new Group(),getPose:()=>aircraft,voiceHost:document.querySelector('aside'),account:null})
                const timer=setInterval(()=>room.update(.1),100)
                const visit=createIslandVisit(document.querySelector('main'),{room,aircraft,get nickname(){return room.nickname}})
                window.room=room
                window.openActivity=id=>visit.open({id,label:id})
                window.endVisit=()=>{clearInterval(timer);visit.dispose();room.dispose()}
            },'/@fs'+fileURLToPath(import.meta.resolve('three')))
            await page.waitForFunction(()=>window.room.race.ready)
            await page.evaluate(()=>openActivity('mountain'))
            await page.frameLocator('iframe').getByText('发车区 · 1 / 8').waitFor({timeout:15000})
        }
        const [host,friend]=guests.map(p=>p.frameLocator('iframe'))
        await host.getByRole('button',{name:'邀请越野赛'}).click()
        await friend.getByRole('button',{name:'加入比赛'}).click()
        await host.getByRole('button',{name:'全员发车'}).click()
        await host.locator('#phase').getByText('山顶冲刺').waitFor({timeout:12000})
        await host.locator('canvas').click()
        await guests[0].keyboard.down('ArrowUp')
        await guests[0].waitForFunction(()=>Number(document.querySelector('iframe').contentDocument.querySelector('#meters').textContent)>3)
        await guests[0].keyboard.up('ArrowUp')
        await host.getByRole('link',{name:'返回飞行'}).click()
        await guests[0].locator('dialog').waitFor({state:'hidden'})
        await guests[1].locator('[data-resume]').click()
        assert.equal(await guests[1].locator('iframe').count(),0)
        const page=guests[0]
        await page.evaluate(()=>openActivity('arcade'))
        const games=page.frameLocator('iframe')
        await games.getByRole('link',{name:/记忆翻牌/}).click()
        const card=games.locator('[data-card]').first()
        await card.click()
        assert.match(await card.getAttribute('aria-label'),/第 1 张/)
        assert.match(await card.getAttribute('class'),/solo-flipped/)
        await games.getByRole('link',{name:'返回飞行'}).click()
        await page.route('**/chat/api/me',r=>r.fulfill({status:401,json:{error:'未登录'}}))
        await page.route('**/chat/api/login',r=>r.fulfill({status:503,json:{error:'测试登录暂不可用'}}))
        const login=page.waitForRequest(r=>new URL(r.url()).pathname==='/chat/api/login')
        await page.evaluate(()=>openActivity('chat'))
        const nickname=await page.evaluate(()=>room.nickname)
        assert.deepEqual((await login).postDataJSON(),{nickname,from_map:true})
        assert.equal(await page.frameLocator('iframe').getByLabel('你的昵称').inputValue(),nickname)
        await page.locator('[data-resume]').click()
        for(const pilot of guests) {
            assert.equal(new URL(pilot.url()).pathname,'/flight-activity-fixture')
            await pilot.evaluate(()=>endVisit())
        }
        assert.deepEqual(errors,[])
    } catch(e) {
        for(const p of guests) console.error(await p.locator('iframe').count()?await p.frameLocator('iframe').locator('body').innerText():await p.locator('body').innerText())
        throw e
    } finally {await browser.close()}
})
