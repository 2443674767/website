import assert from 'node:assert/strict'
import test from 'node:test'
import CANNON from 'cannon'
import SectionStream from '../src/javascript/World/SectionStream.js'

test('prefetch begins near the section and its barrier stays in place until mounting is complete', async () =>
{
    const world = new CANNON.World()
    const body = new CANNON.Body({ mass: 1, shape: new CANNON.Sphere(1) })
    world.addBody(body)
    const time = { on() {}, elapsed: 0 }
    const physics = { time, world, car: { chassis: { body } } }
    const status = { textContent: '' }
    let resolveLoad
    let requests = 0
    let mounts = 0
    const resources = {
        loadGroup()
        {
            requests++
            return new Promise(resolve => { resolveLoad = resolve })
        }
    }
    const stream = new SectionStream({ physics, resources, time, status })
    stream.add('projects', '项目区', [40, 60, -10, 10], () =>
    {
        assert.equal(world.bodies.length, 2)
        mounts++
    })
    stream.update(0)
    assert.equal(requests, 0)

    body.position.x = 24
    stream.update(100)
    assert.equal(requests, 1)
    body.velocity.x = 16
    for(let step = 0; step < 100; step++)
    {
        world.step(1 / 60)
        stream.update(100 + step * 16)
        assert.ok(body.position.x < 40)
    }

    body.position.x = 38
    stream.update(1900)
    assert.match(status.textContent, /项目区/)
    resolveLoad()
    await Promise.resolve()
    assert.equal(mounts, 1)
    assert.equal(world.bodies.length, 1)
    stream.update(2000)
    assert.equal(status.textContent, '')
    body.position.x = 0
    stream.update(2100)
    body.position.x = 42
    stream.update(2200)
    assert.equal(requests, 1)
    assert.equal(mounts, 1)
})

test('free view loads scenery around its focus while the car stays at spawn', async () =>
{
    const body = new CANNON.Body()
    const physics = { world: new CANNON.World(), car: { chassis: { body } } }
    const camera = { mode: 'map', orbitControls: { target: { x: 80, y: 20 } } }
    const stream = new SectionStream({
        physics, camera, time: { on() {} }, status: { textContent: '' },
        resources: { async loadGroup() {} }
    })
    stream.add('projects', '项目区', [75, 85, 15, 25], () => {})
    stream.update(0)
    assert.equal(stream.regions[0].state, 'idle')
    camera.mode = 'free'
    stream.update(1)
    await Promise.resolve()
    assert.equal(stream.regions[0].state, 'ready')
    assert.equal(body.position.x, 0)
})

test('a distant landing waits for the real section through a failed asset request', async t => {
    t.mock.method(console, 'warn', () => {})
    const body = new CANNON.Body()
    const time = {on(){}, elapsed:0}
    const physics = {world:new CANNON.World(), car:{chassis:{body}}, time}
    let loads = 0, mounted = false
    const status = {textContent:''}
    const stream = new SectionStream({physics,time,status,resources:{async loadGroup() {
        if (++loads === 1) throw new Error('interrupted')
    }}})
    stream.add('wigs','彩蛋区',[-3,3,77,83],() => { mounted = true })
    const ready = stream.whenReady('wigs')
    stream.update(0)
    await Promise.resolve()
    assert.equal(mounted,false)
    assert.equal(physics.world.bodies.length,1)
    time.elapsed = 3600
    stream.update(time.elapsed)
    await ready
    assert.equal(mounted,true)
    assert.equal(physics.world.bodies.length,0)
})
