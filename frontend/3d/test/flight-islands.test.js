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
