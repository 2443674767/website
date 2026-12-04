import { expect, test } from '@playwright/test'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createServer } from '../frontend/node_modules/vite/dist/node/index.js'

const mapRoot = fileURLToPath(new URL('../../frontend/3d/src/', import.meta.url))
test.skip(!existsSync(mapRoot), 'Standalone chat checkout does not include the map')
let server, origin
test.beforeAll(async () => {
  server = await createServer({
    root: mapRoot, configFile: false,
    optimizeDeps: { noDiscovery: true, include: [] }, logLevel: 'error',
    server: { host: '127.0.0.1', port: 0, hmr: false },
  })
  await server.listen()
  origin = 'http://127.0.0.1:' + server.httpServer.address().port
})
test.afterAll(async () => { await server?.close() })

// Mount the production HUD and touch targets without loading models or joining a live map.
const hud = `
import '/style/main.css'
import '/style/map-chat.css'
import '/style/map-overview.css'
import '/style/boardPreview.css'
import MapChat from '/javascript/World/MapChat.js'
import MapVoice from '/javascript/World/MapVoice.js'
import MapNickname from '/javascript/World/MapNickname.js'
import MapOverview from '/javascript/World/MapOverview.js'
import Controls from '/javascript/World/Controls.js'
const noop=()=>{}, world={time:{on:noop},sections:{},sharedCars:{profile:{name:'车友',id:'p'}}}
world.physics={car:{chassis:{body:{position:{x:0,y:0},quaternion:{x:0,y:0,z:0,w:1}}}}}
world.controls=new Controls({config:{},sizes:{on:noop}, time:world.time})
if(matchMedia('(pointer:coarse)').matches) {
  world.controls.setTouch()
  for(const name of ['joystick','boost','forward','brake','backward']) world.controls.touch[name].$element.dataset.driveTarget=name
}
world.mapChat=new MapChat({releaseDriving:noop,loadPrivateHistory:async()=>({turns:[],owner_key:'test'})})
new MapOverview(world,noop)
new MapVoice(world)
new MapNickname(world)
const now=Date.now()
world.mapChat.receive([{id:'1-0',time:now,name:'源大侠的小助理',text:'一段多行的地图回答。'.repeat(15)+'\\n'+'地图说明'.repeat(20)}],now)
`

for (const [name, width, height, touch, scale] of [
  ['desktop',1280,800,false,1], ['compact desktop',620,600,false,1],
  ['large type',640,570,false,2], ['phone',390,844,true,1],
  ['small phone',320,568,true,1], ['landscape',667,375,true,1],
]) {
  test('map chat actions fit ' + name, async ({ browser }) => {
    const context = await browser.newContext({ viewport: { width,height }, hasTouch:touch,isMobile:touch })
    try {
      const page = await context.newPage()
      await page.route('**/index.js', route => route.fulfill({contentType:'text/javascript',body:hud}))
      await page.goto(origin)
      await expect(page.locator('.map-chat-toolbar button')).toHaveCount(5)
      await page.evaluate(scale => { document.documentElement.style.fontSize = 16*scale + 'px' }, scale)
      const violations = await page.evaluate(() => {
        const problems = []
        const dock = document.querySelector('.map-chat-toolbar')
        const obstacles = [...document.querySelectorAll('.map-overview,[data-drive-target]')].map(node=>node.getBoundingClientRect())
        const intersects=(a,b)=>a.left<b.right && b.left<a.right && a.top<b.bottom && b.top<a.bottom
        for(const node of [dock,document.querySelector('.map-chat-log')]) {
          const box=node.getBoundingClientRect()
          if(box.left<0 || box.right>innerWidth+1 || box.top<0 || box.bottom>innerHeight+1 || obstacles.some(other=>intersects(box,other))) problems.push({element:node.className,box:box.toJSON(),intersections:obstacles.filter(other=>intersects(box,other)).map(other=>other.toJSON())})
        }
        for(const button of dock.querySelectorAll('button')) {
          const range=document.createRange()
          range.selectNodeContents(button.firstChild)
          if(range.getClientRects().length!==1) problems.push('wrapped: '+button.textContent)
          if(button.scrollWidth>button.clientWidth+1) problems.push('clipped: '+button.textContent)
        }
        return problems
      })
      expect(violations).toEqual([])
      if (!touch) {
        const primary = page.locator('.map-chat-toggle-text')
        await primary.hover()
        await primary.focus()
        await page.keyboard.press('Shift+Tab')
        await page.keyboard.press('Tab')
        const contrast = await primary.evaluate(button => {
          const luminance = color => color.match(/[\d.]+/g).slice(0,3).map(n => {
            const srgb = Number(n)/255
            return srgb <= .04045 ? srgb/12.92 : ((srgb+.055)/1.055)**2.4
          }).reduce((sum,n,i) => sum+n*[.2126,.7152,.0722][i],0)
          const ratio = (a,b) => (Math.max(a,b)+.05)/(Math.min(a,b)+.05)
          const style=getComputedStyle(button)
          return {
            text:ratio(luminance(style.color),luminance(style.backgroundColor)),
            focus:button.matches(':focus-visible') && style.outlineStyle !== 'none'
              ? ratio(luminance(style.outlineColor),luminance(getComputedStyle(button.parentElement).backgroundColor)) : 0,
          }
        })
        expect(contrast.text).toBeGreaterThanOrEqual(4.5)
        expect(contrast.focus).toBeGreaterThanOrEqual(3)
      }
      await page.locator('.map-chat-toggle-text').click()
      await expect(page.locator('.map-chat-compose input')).toBeFocused()
      await page.keyboard.press('Escape')
      await page.locator('.map-chat-toggle-wheel').click()
      await expect(page.locator('.map-chat-wheel')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.locator('.map-chat-history-open')).toHaveCount(0)
      await page.locator('.map-chat-private-open').click()
      await expect(page.locator('.map-private-dialog')).toBeVisible()
      await page.keyboard.press('Escape')
      await page.locator('.map-voice-toggle').click()
      await expect(page.locator('.map-voice-panel')).toBeVisible()
      await page.locator('.map-voice-close').click()
      await page.locator('.map-nickname-open').click()
      await expect(page.locator('.map-nickname-dialog')).toBeVisible()
      await page.keyboard.press('Escape')
      if (!touch) {
        await page.locator('body').click({position:{x:width-6,y:height/2}})
        await page.keyboard.press('Enter')
        await expect(page.locator('.map-chat-compose input')).toBeFocused()
        await page.keyboard.press('Escape')
        await page.keyboard.press('y')
        await expect(page.locator('.map-chat-wheel')).toBeVisible()
      }
    } finally { await context.close() }
  })
}

async function colors(locator) {
  return locator.evaluate(node => {
    const style = getComputedStyle(node)
    const channels = color => color.match(/[.\d]+/g).slice(0,3).map(Number)
    return {text:channels(style.color), surface:channels(style.backgroundColor)}
  })
}

for (const width of [1280,390]) {
  test('map panels and the race lobby use legible light surfaces at '+width, async ({page}) => {
    await page.setViewportSize({width,height:800})
    await page.route('**/index.js',route=>route.fulfill({contentType:'text/javascript',body:hud}))
    await page.goto(origin)
    const primary=page.locator('.map-chat-toggle-text')
    await expect(primary).toBeVisible()
    const action=(await colors(primary)).surface
    expect(action[2]-action[0]).toBeGreaterThan(65)
    await page.locator('.map-voice-toggle').click()
    const join=page.locator('.map-voice-join')
    await join.evaluate(button=>{button.disabled=false})
    await join.hover()
    const hovered=await colors(join)
    expect(hovered.text[0]-hovered.surface[0]).toBeGreaterThan(130)
    await page.locator('.map-voice-close').click()
    await page.locator('.map-chat-private-open').click()
    const panel=await colors(page.locator('.map-private-dialog'))
    expect(Math.min(...panel.surface)).toBeGreaterThan(215)
    expect(Math.max(...panel.text)).toBeLessThan(100)
    await page.keyboard.press('Escape')
    await page.locator('.map-overview').click()
    await expect(page.locator('.map-overview-dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await page.goto(origin+'/race/index.html')
    await expect(page.locator('#enter')).toBeVisible()
    expect(Math.min(...(await colors(page.locator('aside'))).surface)).toBeGreaterThan(215)
    const raceAction=(await colors(page.locator('#enter'))).surface
    expect(raceAction[2]-raceAction[0]).toBeGreaterThan(65)
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  })
}

test('camera and bookshop shortcuts remain separately clickable after driving starts', async ({ page }) => {
  await page.route('**/index.js', route => route.fulfill({
    contentType: 'text/javascript',
    body: `import '/style/main.css'
      import '/style/blog.css'
      for (const item of document.querySelectorAll('.camera-picker, .blog-shortcut')) item.hidden = false`,
  }))
  await page.goto(origin)
  const camera = page.getByRole('combobox', { name: '地图视角' })
  const bookshop = page.getByRole('button', { name: '前往博客书屋' })
  const guide = page.locator('.site-guide summary')
  for (const [width, height] of [[1280, 800], [667, 375], [390, 844], [320, 568]]) {
    await page.setViewportSize({ width, height })
    const a = await camera.boundingBox(), b = await bookshop.boundingBox()
    expect(a && b).toBeTruthy()
    expect(a.x + a.width <= b.x || b.x + b.width <= a.x || a.y + a.height <= b.y || b.y + b.height <= a.y).toBe(true)
    await camera.click({ trial: true })
    await bookshop.click({ trial: true })
    await guide.click()
    await expect(camera).toBeHidden()
    await expect(bookshop).toBeHidden()
    await guide.click()
  }
})

test('personal-map voice keeps guest controls and uses only this map', async ({page}) => {
  const id = '12'.repeat(16)
  const sockets = []
  const requests = []
  await page.routeWebSocket('**/chat/api/map/ws*', ws => {
    sockets.push(ws.url())
    ws.send(JSON.stringify({type:'ready'}))
  })
  await page.route('**/api/world/channels*', route => {
    requests.push(route.request().url())
    return route.fulfill({json:[]})
  })
  const script = hud.replace('new MapVoice(world)', `
    const voice = new MapVoice(world)
    world.sharedCars.mapId = '${id}'
    world.sharedCars.headers = {Authorization:'Bearer ' + 'a'.repeat(64)}
    voice.setPersonalMap(true)
    voice.connected()
  `)
  await page.route('**/index.js', route => route.fulfill({contentType:'text/javascript',body:script}))
  await page.goto(origin)
  await expect(page.locator('.map-voice-toggle')).toBeVisible()
  await page.locator('.map-voice-toggle').click()
  await expect(page.locator('.map-voice-join')).toBeEnabled()
  await expect(page.locator('.map-voice-create')).toBeHidden()
  expect(new URL(sockets[0]).searchParams.get('map_id')).toBe(id)
  expect(requests).toEqual([])
})

test('flight guest sees same-map aircraft and leaves the room with its map ID', async ({page}) => {
  const id='00000000000000000000000000009701'
  const departures=[]
  const writes=[]
  await page.route('**/api/world/map-visit',route=>{writes.push(route.request().postData());return route.fulfill({json:{lease:'park'}})})
  const poseUpdates=[]
  await page.route('**/api/world/player?*',route=>{
    if(route.request().method()==='DELETE') {
      departures.push(route.request().url())
      return route.fulfill({status:204})
    }
    poseUpdates.push(route.request().url())
    return route.fulfill({json:{self:{id:'a',name:'游客A'},peers:[{id:'b',name:'游客B',pose:[9,12,3,0,0,0,1]}]}})
  })
  await page.routeWebSocket('**/chat/api/map/ws*',ws=>ws.send(JSON.stringify({type:'ready'})))
  await page.routeWebSocket('**/api/world/ws*',ws=>ws.close())
  await page.route('**/index.js', route=>route.fulfill({contentType:'text/javascript',body:`
    import {createFlightRoom} from '/flight/flight-room.js'
    import {Group} from '/@fs${mapRoot}../node_modules/three/build/three.module.js'
    const scene=new Group(), pilot=new Group(), voiceHost=document.createElement('div')
    document.body.append(voiceHost)
    window.flight=createFlightRoom({map:{id:'${id}'},scene,voiceHost,account:null,visit:null,
      createDrone:()=>new Group(),getPose:()=>pilot})
    window.scene=scene
    window.tick=setInterval(()=>window.flight.update(.1),50)
  `}))
  await page.goto(origin)
  await expect.poll(()=>page.evaluate(()=>window.scene?.children.length)).toBe(1)
  await expect.poll(()=>page.evaluate(()=>window.scene.children[0].position.toArray())).toEqual([9,3,12])
  await page.evaluate(()=>{clearInterval(window.tick);window.flight.dispose()})
  expect(await page.evaluate(()=>window.scene.children.length)).toBe(0)
  await expect.poll(()=>departures.length).toBe(1)
  expect(new URL(departures[0]).searchParams.get('map_id')).toBe(id)
  expect(writes).toEqual([])
  expect(new URL(poseUpdates[0]).searchParams.get('map_id')).toBe(id)
})

test('flight account restores altitude and saves the aircraft under the selected map', async ({page}) => {
  const id='00000000000000000000000000009701'
  const visits=[]
  await page.route('**/api/world/map-visit',route=>{
    visits.push(route.request().postDataJSON())
    return route.fulfill({json:{lease:'current'}})
  })
  await page.route('**/api/world/player?*',route=>route.fulfill({status:204}))
  await page.route('**/index.js',route=>route.fulfill({contentType:'text/javascript',body:`
    import {createFlightRoom} from '/flight/flight-room.js'
    import {Group} from '/@fs${mapRoot}../node_modules/three/build/three.module.js'
    const pilot = window.pilot = new Group()
    const voiceHost=document.createElement('div')
    document.body.append(voiceHost)
    window.room=createFlightRoom({map:{id:'${id}'}, account:{id:'pilot'},
      visit:{mapId:'${id}',position:[5,-9,28],quaternion:[0,1,0,0]},
      scene:new Group(),voiceHost,createDrone:()=>new Group(),getPose:()=>pilot,
      restorePose:({position,quaternion})=>{pilot.position.fromArray(position);pilot.quaternion.fromArray(quaternion)}
    })
  `}))
  await page.goto(origin)
  await expect.poll(()=>visits.length).toBe(1)
  expect(await page.evaluate(()=>window.pilot.position.toArray())).toEqual([5,28,-9])
  expect(visits[0]).toEqual({mapId:id,position:[5,-9,28],quaternion:[0,1,0,0],seq:0,lease:''})
  await page.evaluate(()=>{window.pilot.position.y+=2;window.room.dispose()})
  await expect.poll(()=>visits.length).toBe(2)
  expect(visits[1]).toEqual({mapId:id,position:[5,-9,30],quaternion:[0,1,0,0],seq:1,lease:'current'})
})
