import assert from 'node:assert/strict'
import test from 'node:test'
import CANNON from 'cannon'
import * as THREE from 'three'
import { Howl } from 'howler'
import EventEmitter from '../src/javascript/Utils/EventEmitter.js'
import Time from '../src/javascript/Utils/Time.js'
import Car from '../src/javascript/World/Car.js'
import Sounds from '../src/javascript/World/Sounds.js'

function simulationClock(t)
{
    let animationTime = 1000
    let wallTime = 1700000000000
    let next
    t.mock.method(Date, 'now', () => wallTime)
    t.mock.method(performance, 'now', () => animationTime)
    globalThis.window = { performance, requestAnimationFrame(callback) { next = callback } }
    t.after(() => { delete globalThis.window })
    const time = new Time()
    function frame(ms, wallMs = ms)
    {
        animationTime += ms
        wallTime += wallMs
        next(animationTime)
    }
    return { time, frame }
}

test('physics and movement receive positive steps across repeated timestamps and a system clock change', t =>
{
    const { time, frame } = simulationClock(t)
    const steps = []
    time.on('tick', () => steps.push(time.delta))
    frame(16)
    assert.equal(steps.at(-1), 16)
    frame(0)
    frame(16, -2000)
    frame(5000)
    assert.deepEqual(steps, [16, 16, 60])
})

test('teleporting a stopped chassis keeps the engine idle and ordinary driving still changes its speed', t =>
{
    const { time, frame } = simulationClock(t)
    const body = new CANNON.Body({ mass: 1 })
    const object = new THREE.Object3D()
    const effects = []
    const car = Object.assign(Object.create(Car.prototype), {
        time,
        physics: { car: { chassis: { body } } },
        chassis: { object, oldPosition: object.position.clone() },
        controls: { actions: {} },
        sounds: { engine: {}, play: name => effects.push(name) }
    })
    car.setMovement()
    frame(6000)
    body.position.set(85, -48, .45)
    object.position.copy(body.position)
    frame(0)
    assert.ok(Number.isFinite(car.sounds.engine.speed), 'engine speed became ' + car.sounds.engine.speed)
    frame(17)
    assert.equal(car.sounds.engine.speed, 0)
    assert.deepEqual(effects, [])

    car.chassis.oldPosition.copy(object.position)
    body.quaternion.setFromAxisAngle(new CANNON.Vec3(0, 0, 1), Math.PI / 2)
    object.quaternion.copy(body.quaternion)
    body.velocity.set(0, 20, 0)
    body.position.y += .34
    object.position.copy(body.position)
    frame(17)
    assert.ok(Math.abs(car.sounds.engine.speed - .34) < 1e-9)
})

test('the engine sends finite audio parameters and resumes normal modulation after an invalid speed sample', t =>
{
    t.mock.method(Howl.prototype, 'play', () => {})
    const sounds = Object.create(Sounds.prototype)
    sounds.time = new EventEmitter()
    sounds.setEngine()
    const engine = sounds.engine
    t.after(() => engine.sound.unload())
    const rates = [], volumes = []
    t.mock.method(engine.sound, 'rate', value => rates.push(value))
    t.mock.method(engine.sound, 'volume', value => volumes.push(value))
    engine.volume.master = 1

    engine.speed = NaN
    sounds.time.trigger('tick')
    engine.speed = .34
    sounds.time.trigger('tick')

    assert.ok(rates.every(value => Number.isFinite(value) && value >= engine.rate.min && value <= engine.rate.max))
    assert.ok(volumes.every(value => Number.isFinite(value) && value >= 0 && value <= 1))
    assert.ok(rates.at(-1) > engine.rate.min)
    assert.ok(volumes.at(-1) > engine.volume.min)
})
