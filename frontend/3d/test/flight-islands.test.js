import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { Vector3 } from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { Octree } from 'three/addons/math/Octree.js'
import { places } from '../src/javascript/World/MapLayout.js'
import { FlightMotion } from '../src/flight/motion.js'

test('every driving landmark has a distinct modeled island and a reachable flight entrance', async () => {
    const bytes = await readFile(new URL('../static/models/sky-islands/islands.glb', import.meta.url))
    const { scene } = await new GLTFLoader().parseAsync(bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength), '')
    const tree = new Octree().fromGraphNode(scene)
    const spawn = scene.getObjectByName('Spawn_Player').getWorldPosition(new Vector3())
    const motion = new FlightMotion(spawn)
    // Traverse the new raised mountain gate with a full rotor-clearance sphere.
    // Then nudge into each front column to verify that the carved opening is real.
    const gate = scene.getObjectByName('Landmark_intro').position
    for(let along = 6; along >= -4; along -= .25) {
        motion.reset(new Vector3(gate.x, gate.y + 3.4, gate.z + along))
        assert.equal(tree.sphereIntersect(motion.body), false, 'mountain gate flight path at ' + along)
    }
    for(const side of [-1, 1]) {
        motion.reset(new Vector3(gate.x + side * 2.15, gate.y + 3.4, gate.z + .72))
        assert.ok(tree.sphereIntersect(motion.body), 'missing mountain gate column on side ' + side)
    }
    const centers = []
    for (const id of Object.keys(places)) {
        const terrain = scene.getObjectByName('Realm_' + id)
        const building = scene.getObjectByName('Landmark_' + id)
        const entrance = scene.getObjectByName('Portal_' + id)
        assert.ok(terrain?.isMesh && building?.isMesh && entrance, id + ' needs its terrain, landmark and entrance')
        const point = entrance.getWorldPosition(new Vector3())
        motion.reset(point)
        assert.ok(motion.position.equals(point), id + ' entrance outside flight limits')
        assert.equal(tree.sphereIntersect(motion.body), false, id + ' entrance blocks the aircraft')
        assert.ok(centers.every(other => other.distanceTo(point) > 12), id + ' shares another entrance')
        centers.push(point)
    }
})
