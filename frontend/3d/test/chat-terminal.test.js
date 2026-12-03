import test from 'node:test'
import assert from 'node:assert/strict'
import * as THREE from 'three'
import ChatSection from '../src/javascript/World/Sections/ChatSection.js'

import { places } from '../src/javascript/World/MapLayout.js'

test('the chat terminal at the central plaza has an entrance and refreshes the online count', async () =>
{
    const previousDocument = globalThis.document
    const previousWindow = globalThis.window
    const previousFetch = globalThis.fetch
    const callbacks = []
    const time = { elapsed: 0, on: (_, callback) => callbacks.push(callback) }
    let count = 0
    let requests = 0
    globalThis.fetch = async url =>
    {
        assert.equal(url, '/chat/api/online')
        requests++
        return { ok: count >= 0, json: async () => ({ count }) }
    }
    const areas = []
    const visits = []
    const bodies = []
    globalThis.document = { createElement: () => ({ getContext: () => ({ fillRect() {}, fillText() {} }) }) }
    globalThis.window = { matchMedia: () => ({ matches: true }), open: (...args) => visits.push(args) }
    try
    {
        const cameraTarget = new THREE.Vector3(places.intro.x, places.intro.y, 0)
        const section = new ChatSection({
            ...places.chat,
            sharedCars: { profile: { name: '车友 #木&火' } },
            areas: { add: options => ({ on: (event, callback) => areas.push({ ...options, event, callback }) }) },
            physics: { world: { addBody: body => bodies.push(body) } },
            renderer: { domElement: { addEventListener() {} } },
            camera: { instance: new THREE.PerspectiveCamera(), target: cameraTarget },
            time
        })
        assert.equal(section.container.name, '聊天室通信终端')
        const icon = section.container.getObjectByName('悬浮对话图标')
        assert.ok(icon.isMesh)
        const status = section.container.getObjectByName('聊天室在线人数')
        assert.ok(status.isSprite)
        assert.equal(status.parent, icon.parent)
        assert.ok(status.position.z > icon.position.z)
        const tick = () => Promise.all(callbacks.map(callback => callback()))
        await tick()
        assert.equal(requests, 0, 'the spawn is outside the central terminal’s update radius')
        cameraTarget.set(places.crossroads.x, places.crossroads.y, 0)
        await tick()
        assert.equal(status.userData.label, '0 人在线')
        count = 2
        time.elapsed = 9999
        await tick()
        assert.equal(requests, 1)
        time.elapsed = 10000
        await tick()
        assert.equal(status.userData.label, '2 人在线')
        count = -1
        time.elapsed = 20000
        await tick()
        assert.equal(status.userData.label, '状态暂不可用')
        assert.equal(bodies.length, 1)
        assert.equal(bodies[0].position.x, places.chat.x)
        assert.equal(bodies[0].position.y, places.chat.y)
        assert.ok(Math.hypot(areas[0].position.x - places.crossroads.x, areas[0].position.y - places.crossroads.y) < 12)
        assert.equal(areas.length, 1)
        assert.ok(areas[0].position.y < section.container.position.y - 2)
        assert.equal(areas[0].event, 'interact')
        areas[0].callback()
        areas[0].callback()
        assert.equal(visits.length, 1)
        const [href, target, features] = visits[0]
        const url = new URL(href, 'https://example.com')
        assert.equal(url.pathname, '/chat/')
        assert.equal(url.search, '')
        assert.equal(new URLSearchParams(url.hash.slice(1)).get('map_nickname'), '车友 #木&火')
        assert.deepEqual([target, features], ['_blank', 'noopener'])
    }
    finally
    {
        globalThis.document = previousDocument
        globalThis.window = previousWindow
        globalThis.fetch = previousFetch
    }
})
