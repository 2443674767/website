import assert from 'node:assert/strict'
import test from 'node:test'
import * as THREE from 'three'
import RemoteMotion, { applyPoseDelta, playbackDelay } from '../src/javascript/World/RemoteMotion.js'

function state(updatedAt, x, heading = 0, motionEpoch = 4)
{
    const q = new THREE.Quaternion().setFromAxisAngle(new THREE.Vector3(0, 0, 1), heading)
    return { pose: [x, 0, .4, ...q.toArray()], steering: x / 10, updatedAt, motionEpoch }
}

test('compact updates retain untouched wire values and reconstruct steering, timestamps and teleports', () =>
{
    const player = state(1000, 1)
    applyPoseDelta(player, [0, 20, 1 | 32 | 128 | 256, 2.5, .707, -.4, 7], 1145)
    assert.deepEqual(player, { pose: [2.5, 0, .4, 0, 0, .707, 1], steering: -.4, updatedAt: 1125, motionEpoch: 7 })
    applyPoseDelta(player, [0, -2, 64, .707], 1248)
    assert.deepEqual(player.pose.slice(3), [0, 0, .707, .707])
    assert.equal(player.updatedAt, 1250)
})

test('remote motion interpolates server samples at render cadence despite repeated or late snapshots', () =>
{
    const motion = new RemoteMotion()
    const car = new THREE.Group()
    motion.push(state(1000, 0, Math.PI * .9))
    motion.push(state(1125, 1.25, -Math.PI * .9))
    motion.push(state(1125, 1.25, -Math.PI * .9))
    motion.push(state(1100, -20))
    motion.push(state(1250, 2.5))
    for(let t = 1000; t < 1250; t += 10)
    {
        const steering = motion.sample(t, car)
        assert.ok(Math.abs(car.position.x - (t - 1000) / 100) < .0001)
        assert.ok(Math.abs(steering - car.position.x / 10) < .0001)
        if(t === 1060) assert.ok(Math.abs(car.quaternion.z) > .99, 'shortest arc through 180 degrees')
    }
    motion.sample(1700, car)
    assert.equal(car.position.x, 2.5)
})

test('fast driving stays continuous across a missed poll while intentional teleports snap once', () =>
{
    const motion = new RemoteMotion()
    const car = new THREE.Group()
    motion.push(state(1000, 0))
    motion.push(state(1500, 7))
    motion.sample(1250, car)
    assert.equal(car.position.x, 3.5)
    motion.push(state(1625, 35, 0, 5))
    motion.sample(1400, car)
    assert.equal(car.position.x, 35)
    motion.push(state(1750, 36, 0, 5))
    motion.sample(1687.5, car)
    assert.equal(car.position.x, 35.5)
})

test('two out-of-phase 8 Hz polls deliver continuous motion on the observer render clock', () =>
{
    const motion = new RemoteMotion()
    const car = new THREE.Group()
    let previousX
    let packet = 0
    for(let now = 0; now <= 2000; now += 10)
    {
        const authoredAt = packet * 125
        const arrival = authoredAt + 124 + [0, 20, 40][packet % 3]
        if(now >= arrival)
        {
            motion.push(state(authoredAt, authoredAt / 100), now, now - playbackDelay)
            packet++
        }
        if(!motion.latest) continue
        motion.sample(now - playbackDelay, car)
        if(now > 500) assert.ok(Math.abs(car.position.x - previousX - .1) < .00001, 'uniform motion at ' + now)
        previousX = car.position.x
    }
})

test('a packet received 120 ms after capture resumes at the held pose, while later packets continue the blend', () =>
{
    const motion = new RemoteMotion()
    const car = new THREE.Group()
    motion.push(state(1000, 0))
    motion.push(state(1125, 1))
    const firstPlayback = 4800 + 120 - playbackDelay
    motion.sample(firstPlayback - 16, car)
    assert.equal(car.position.x, 1)
    motion.push(state(4800, 9), 4920, firstPlayback)
    motion.sample(firstPlayback, car)
    assert.equal(car.position.x, 1)
    motion.sample(firstPlayback + 16, car)
    assert.ok(car.position.x > 1 && car.position.x < 2)
    motion.push(state(4800, 9), 4940, firstPlayback + 20)
    motion.push(state(4925, 10), 5045, firstPlayback + 125)
    motion.sample(firstPlayback + 125, car)
    assert.ok(car.position.x > 2 && car.position.x < 9)
    motion.sample(4925, car)
    assert.equal(car.position.x, 10)
})
