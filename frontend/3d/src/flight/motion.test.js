import test from 'node:test'
import assert from 'node:assert/strict'
import { BoxGeometry, Mesh, MeshBasicMaterial, Vector3 } from 'three'
import { Octree } from 'three/addons/math/Octree.js'
import { FlightMotion } from './motion.js'

const spawn = new Vector3(0, 5, 20)
const idle = { forward: 0, turn: 0, lift: 0 }
function fly(motion, seconds, input = idle, tree) {
    for(let frame = 0; frame < seconds * 60; frame++) motion.update(input, 1 / 60, tree)
}

test('hover holds position and releasing the controls brings the drone to rest', () => {
    const motion = new FlightMotion(spawn)
    fly(motion, 2)
    assert.deepEqual(motion.position, spawn)
    fly(motion, 1, { forward: 1, turn: 0, lift: 1 })
    assert.ok(motion.position.z < 15 && motion.position.y > 7)
    fly(motion, 3)
    assert.ok(motion.velocity.length() < 0.001)
    motion.reset()
    assert.deepEqual(motion.position, spawn)
    assert.equal(motion.velocity.length(), 0)
    assert.equal(motion.heading, 0)
})

test('turning right changes the forward heading and reset recovers from invalid coordinates', () => {
    const motion = new FlightMotion(spawn)
    fly(motion, 1, { ...idle, turn: 1 })
    fly(motion, 1, { ...idle, forward: 1 })
    assert.ok(motion.position.x > 5)
    motion.position.y = NaN
    fly(motion, 1)
    assert.deepEqual(motion.position, spawn)
})

test('the drone stops against a thin island face and can back away', () => {
    const wall = new Mesh(new BoxGeometry(14, 14, 0.2), new MeshBasicMaterial())
    wall.position.set(0, 5, 15)
    const world = new Octree().fromGraphNode(wall)
    const motion = new FlightMotion(spawn)
    fly(motion, 2, { ...idle, forward: 1 }, world)
    assert.ok(motion.position.z >= 16.1 && motion.position.z < 17)
    assert.ok(Math.abs(motion.velocity.z) < 0.001)
    fly(motion, 1, { ...idle, forward: -1 }, world)
    assert.ok(motion.position.z > 19)
    wall.geometry.dispose()
    wall.material.dispose()
})
