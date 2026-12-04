import test from 'node:test'
import assert from 'node:assert/strict'
import CANNON from 'cannon'
import * as THREE from 'three'
import SharedCars from '../src/javascript/World/SharedCars.js'

const frame = (name = '游客001', extra = {}) => ({
    self: { id: 'driver', name, pose: [0, 0, 12, 0, 0, 0, 1], body: 'blue', tire: 'gray' },
    peers: [], peerCursor: 'one', online: 1, serverTime: Date.now(), ...extra
})

function setup(t, savedName, initialMap = 'default')
{
    const sockets = [], storage = new Map(), deletions = []
    if(savedName) storage.set('personal-hub-map-nickname', savedName)
    const globals = {
        location: new URL('https://example.test/3d/'), window: new EventTarget(),
        document: { body: { append() {} }, createElement: () => ({ setAttribute() {}, getContext: () => ({
            beginPath() {}, rect() {}, fill() {}, fillText() {}, measureText: text => ({ width: Array.from(text).length * 28 })
        }) }) },
        localStorage: { getItem: key => storage.get(key) ?? null, setItem: (key, val) => storage.set(key, val) },
        fetch: async (url, options) => { deletions.push([url, options.method]); return new Response('') },
        WebSocket: class {
            static OPEN = 1
            constructor(url, protocols) { Object.assign(this, { url, protocols, readyState: 0, sent: [] }); sockets.push(this) }
            open() { this.readyState = 1; this.protocol = 'map-world'; this.onopen() }
            send(data) { this.sent.push(JSON.parse(data)) }
            receive(data) { this.onmessage({ data: JSON.stringify(data) }) }
            close() { this.readyState = 3; this.onclose?.() }
        }
    }
    for(const [key, value] of Object.entries(globals)) {
        const descriptor = Object.getOwnPropertyDescriptor(globalThis, key)
        Object.defineProperty(globalThis, key, { configurable: true, writable: true, value })
        t.after(() => descriptor ? Object.defineProperty(globalThis, key, descriptor) : delete globalThis[key])
    }
    const world = {
        config: {}, container: new THREE.Group(), time: { on() {} }, controls: { on() {} },
        car: { chassis: { object: new THREE.Group() }, wheels: { items: [] } },
        physics: { world: new CANNON.World(), car: {
            chassis: { body: new CANNON.Body() }, vehicle: { wheelInfos: [{ steering: 0 }] },
            options: { chassisWidth: 1, chassisDepth: 2, chassisHeight: 1, chassisOffset: new CANNON.Vec3() }
        } },
        resources: { items: {}, loadGroup: async () => {} },
        mapChat: { resetChannel() {} }
    }
    const cars = new SharedCars(world)
    if(initialMap) cars.switchMap(initialMap)
    const finish = async () => { await new Promise(resolve => setImmediate(resolve)); clearTimeout(cars.timer) }
    return { cars, sockets, storage, deletions, finish }
}

test('the room socket is reused, nicknames persist only after confirmation and fresh sockets request a baseline', async t => {
    const { cars, sockets, storage, finish } = setup(t, '甲')
    await cars.join()
    assert.equal(sockets.length, 1)
    const socket = sockets[0]
    assert.deepEqual(socket.protocols, ['map-world', cars.token])
    assert.equal(socket.url.toString(), 'wss://example.test/api/world/ws?channel_id=public')
    socket.open()
    assert.equal(socket.sent[0].nickname, '甲')
    socket.receive(frame('甲'))
    await finish()
    const saved = cars.setNickname('乙')
    let done = false
    saved.then(() => { done = true })
    const next = cars.exchange()
    assert.equal(socket.sent[1].nickname, '乙')
    assert.equal(socket.sent[1].peerCursor, 'one')
    assert.equal(done, false)
    assert.equal(storage.get('personal-hub-map-nickname'), '甲')
    socket.receive(frame('乙'))
    await Promise.all([next, saved])
    await finish()
    assert.equal(cars.profile.name, '乙')
    assert.equal(storage.get('personal-hub-map-nickname'), '乙')
    socket.close()
    const reconnected = cars.exchange()
    const fresh = sockets[1]
    fresh.open()
    assert.equal(fresh.sent[0].nickname, '乙')
    assert.equal(fresh.sent[0].peerCursor, '0')
    assert.equal(fresh.sent[0].overviewVersion, '0')
    fresh.receive(frame('乙'))
    await reconnected
    await finish()
    cars.leave()
})

test('a broken delta baseline recovers on the same connected socket without reporting a network outage', async t => {
    const { cars, sockets, finish } = setup(t)
    await cars.join()
    assert.ok(sockets[0], 'world socket was opened')
    sockets[0].open()
    sockets[0].receive(frame())
    await finish()
    const next = cars.exchange()
    sockets[0].receive(frame('游客001', { peerDelta: true, poses: [[3,0,1,10]], peerCursor: 'bad' }))
    await next
    await finish()
    assert.equal(cars.peerCursor, '0')
    assert.equal(cars.status.textContent, '')
    assert.equal(sockets.length, 1)
    cars.leave()
})


test('a server respawn restores the saved nickname on the live socket and long labels gain a second line', async t => {
    const name = '旅'.repeat(24)
    const { cars, sockets, finish } = setup(t, name)
    await cars.join()
    const ws = sockets[0]
    ws.open()
    ws.receive(frame(name))
    await finish()
    assert.equal(cars.label.material.map.image.height, 96)
    assert.ok(cars.label.material.map.image.width > 256)
    const expired = cars.exchange()
    assert.equal(ws.sent.at(-1).nickname, undefined)
    ws.receive(frame('游客002', { spawned: true }))
    await expired
    await finish()
    const restore = cars.exchange()
    assert.equal(ws.sent.at(-1).nickname, name)
    ws.receive(frame(name))
    await restore
    await finish()
    assert.equal(cars.profile.name, name)
    cars.leave()
})

test('a peer rename updates its nameplate while retaining the car and its interpolation history', async t => {
    const { cars, sockets, finish } = setup(t)
    await cars.join()
    const ws = sockets[0]
    ws.open()
    const peer = { ...frame('甲').self, id: 'other' }
    ws.receive(frame('自己', { peers: [peer] }))
    await finish()
    const prior = cars.peers.get('other')
    const label = prior.label
    const renamed = cars.exchange()
    ws.receive(frame('自己', { peerDelta: true, peers: [{ ...peer, name: '乙' }], peerCursor: 'new' }))
    await renamed
    await finish()
    assert.equal(cars.peers.get('other'), prior)
    assert.equal(prior.profile.name, '乙')
    assert.notEqual(prior.label, label)
    const broken = cars.exchange()
    ws.receive(frame('自己', { peerDelta: true, poses: [[0, 0, 1]], peerCursor: 'broken' }))
    await broken
    await finish()
    assert.equal(cars.peerCursor, '0')
    assert.deepEqual(prior.profile.pose, peer.pose)
    cars.leave()
})

test('rapid channel switches reject an unconfirmed rename and await prior departure from the same room', async t => {
    const { cars, sockets, finish, storage } = setup(t, '原名')
    await cars.join()
    sockets[0].open()
    sockets[0].receive(frame('原名'))
    await finish()
    const save = assert.rejects(cars.setNickname('待确认'), /离开/)
    const pending = cars.exchange()
    let release
    const sent = []
    globalThis.fetch = async (url, {method}) => {
        assert.equal(method, 'DELETE')
        sent.push(url)
        if(url === '/api/world/player') await new Promise(resolve => { release = resolve })
        return new Response('')
    }
    cars.switchChannel('other')
    await finish()
    assert.equal(sockets[0].readyState, 3)
    assert.equal(sockets.length, 2)
    cars.switchChannel('public')
    await finish()
    assert.equal(sockets.length, 2)
    assert.deepEqual(sent, ['/api/world/player', '/api/world/player?channel_id=other'])
    release()
    await Promise.all([save,pending,finish()])
    const ws = sockets[2]
    ws.open()
    assert.equal(ws.sent[0].nickname, '原名')
    assert.equal(storage.get('personal-hub-map-nickname'), '原名')
    ws.receive(frame('原名'))
    await finish()
    cars.leave()
    release()
})

test('rejects a failed rename, distinguishes throttling from capacity, and keeps the socket usable', async t => {
    const { cars, sockets, storage, finish } = setup(t, '损'.repeat(500))
    await cars.join()
    const ws = sockets[0]
    ws.open()
    assert.equal(ws.sent[0].nickname, undefined)
    ws.receive(frame())
    await finish()
    const rejected = assert.rejects(cars.setNickname('新名'), /暂时不可用/)
    const next = cars.exchange()
    ws.receive({ status: 503, error: '暂时不可用' })
    await Promise.all([next, rejected])
    await finish()
    assert.notEqual(storage.get('personal-hub-map-nickname'), '新名')
    for(const [error, notice] of [['sending too quickly', /过快/], ['shared map is full', /已满/]]) {
        const retry = cars.exchange()
        ws.receive({ status: 429, error })
        await retry
        await finish()
        assert.match(cars.status.textContent, notice)
    }
    const success = cars.exchange()
    ws.receive(frame())
    await success
    await finish()
    assert.equal(cars.status.textContent, '')
    assert.equal(sockets.length, 1)
    cars.leave()
})

test('public assistant commands use the current world channel and player credentials', async t => {
    const { cars } = setup(t)
    cars.channel = 'track'
    cars.profile = frame().self
    cars.headers = { Authorization: 'Bearer driver', 'Content-Type': 'application/json' }
    const requests = []
    const message = { id: '10-0', name: '游客', text: '/chat 在吗', time: 10 }
    globalThis.fetch = async (url, options) => {
        requests.push([url, options.method, options.headers.Authorization, JSON.parse(options.body)])
        return Response.json(message)
    }
    const payload = { text: '在吗', nonce: '1234567890abcdef' }
    assert.deepEqual(await cars.sendMessage(payload, true), message)
    await cars.sendMessage(payload)
    assert.deepEqual(requests, [
        ['/api/world/assistant?channel_id=track', 'POST', 'Bearer driver', payload],
        ['/api/world/message?channel_id=track', 'POST', 'Bearer driver', payload]
    ])
})

test('the separate private view uses the cookie-bound map AI API for history and replies', async t => {
    const { cars } = setup(t)
    cars.channel = 'track'
    cars.headers = { Authorization: 'Bearer driver', 'Content-Type': 'application/json' }
    cars.profile = frame().self
    const requests = []
    const thread = { owner_key: 'browser', conversation_id: 14, scope: 'browser', turns: [] }
    const reply = { answer: '私聊回答', turn_id: 20, conversation_id: 14 }
    globalThis.fetch = async (url, options) => {
        requests.push([url, options.method || 'GET', options.credentials, options.body])
        return Response.json(options.body ? reply : thread)
    }
    assert.deepEqual(await cars.privateDialogue(), thread)
    const payload = { owner_key: 'browser', conversation_id: 14, text: '私聊问题', client_id: 'key' }
    assert.deepEqual(await cars.privateDialogue(payload), reply)
    assert.deepEqual(requests, [
        ['/chat/api/map/ai?channel_id=track', 'GET', 'same-origin', undefined],
        ['/chat/api/map/ai?channel_id=track', 'POST', 'same-origin', JSON.stringify(payload)]
    ])
})

test('initial map resolution and switches keep drivers, channel voice, and departures in their own world', async t => {
    const { cars, sockets, deletions, finish } = setup(t, '', null)
    let voices = 0
    cars.world.mapVoice = { connected() { voices++ }, disconnected() {} }
    cars.world.mapVisits = { restoredPose: [31, 5, 1, 0, 0, 0, 1] }
    await cars.join()
    assert.equal(sockets.length, 0)
    const map = 'a'.repeat(32)
    cars.switchMap(map)
    await finish()
    const [ws] = sockets
    assert.equal(ws.url.search, '?map_id=' + map)
    ws.open()
    assert.equal(ws.sent[0].restore, true)
    ws.receive(frame())
    await finish()
    assert.equal(voices, 1)
    cars.switchChannel('other')
    assert.equal(sockets.length, 1)
    assert.equal(cars.channelURL('/api/world/message'), '/api/world/message?map_id=' + map)
    await assert.rejects(cars.privateDialogue(), /默认地图/)
    cars.switchMap('default')
    await finish()
    assert.deepEqual(deletions, [['/api/world/player?map_id=' + map, 'DELETE']])
    assert.equal(sockets[1].url.search, '?channel_id=public')
    cars.leave()
})

test('an expired lease can restore the latest parking checkpoint even on an already-open socket', async t => {
    const {cars, sockets, finish} = setup(t)
    cars.world.mapVisits = { restoredPose: null, session: { lease: 'current' } }
    await cars.join()
    const [ws] = sockets
    ws.open()
    assert.equal(ws.sent[0].restore, undefined)
    ws.receive(frame())
    await finish()
    const next = cars.exchange()
    try {
        assert.equal(ws.sent[1].restore, true)
    } finally {
        ws.receive(frame())
        await next
        await finish()
        cars.leave()
    }
})
