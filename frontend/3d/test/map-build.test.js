import assert from 'node:assert/strict'
import test from 'node:test'
import * as THREE from 'three'
import CANNON from 'cannon'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'

const generated = { id: 'ramp-a', name: '练车坡', kind: 'ramp', width: 4, length: 8, height: 2 }
const close = (a, b) => assert.ok(Math.abs(a - b) < 0.001, `${a} differs from ${b}`)
import { loadBuildVisual, prepareUploadedVisual } from '../src/build/model.js'
import { getCollisionHulls } from '../src/build/colliders.js'
import { BuildLayout } from '../src/build/layout.js'
function fixture(BuildLayout, loadBuildVisual, records = new Map()) {
    const physics = new CANNON.World()
    const scene = new THREE.Group()
    const storage = {get length() { return records.size }, key:i => [...records.keys()][i], removeItem:key => records.delete(key),
        getItem:key => records.get(key), setItem:(key,value) => records.set(key,value)}
    const layout = new BuildLayout({ scene, physics, storage, loadVisual: loadBuildVisual, fetchModel: async () => generated })
    return {layout, physics, scene, records}
}
function wheelHeight(physics, x, y) {
    const result = new CANNON.RaycastResult()
    assert.ok(physics.raycastClosest(new CANNON.Vec3(x,y,50), new CANNON.Vec3(x,y,-50), {skipBackfaces:true}, result), `wheel missed at ${x},${y}`)
    return result.hitPointWorld.z
}
test('ramps rise continuously under the wheel after rotating and scaling the placed model', async () => {
    const {layout, physics} = fixture(BuildLayout, loadBuildVisual)
    const item = await layout.add(generated, [8, 2, 1])
    layout.edit(item.id, {rotation:[0, 0, 90], scale:[0.5, 2, 3]})
    close(wheelHeight(physics, 14, 2), 1.75)
    close(wheelHeight(physics, 8, 2), 4)
    close(wheelHeight(physics, 2, 2), 6.25)
})
test('uploaded Y-up geometry lands on Z=0 and each nested, transformed mesh has a matching collider', async () => {
    const upload = new THREE.Group()
    const geo = new THREE.BufferGeometry()
    geo.setAttribute('position', new THREE.Float32BufferAttribute([-1,0,2, 1,0,2, -1,2,-2, 1,0,2, 1,2,-2, -1,2,-2],3))
    const slope = new THREE.Mesh(geo)
    slope.position.set(7, 12, -4)
    upload.add(slope)
    const visual = await prepareUploadedVisual(upload)
    const bounds = new THREE.Box3().setFromObject(visual)
    close(bounds.min.z, 0); close(bounds.min.x, -1); close(bounds.max.y, 2)
    const {layout, physics} = fixture(BuildLayout, async () => visual)
    const item = await layout.add({...generated,kind:'glb'}, [0,0,0])
    layout.edit(item.id, {rotation:[0,0,90],scale:[2,1,2]})
    close(wheelHeight(physics, 1, 0), 1)
    close(wheelHeight(physics, -1, 0), 3)
})
test('reload restores authored transforms and physical behavior after simulation, then deletion persists', async () => {
    const {layout, physics, records} = fixture(BuildLayout, loadBuildVisual)
    const item = await layout.add(generated, [20,10,8])
    layout.edit(item.id, {fixed:false,rotation:[4,5,6],scale:[3,2,1]})
    physics.gravity.set(0,0,-10)
    for(let i=0;i<120;i++) physics.step(1/60)
    layout.tick()
    assert.ok(physics.bodies[0].position.z < 1)
    const next = fixture(BuildLayout, loadBuildVisual, records)
    await next.layout.restore()
    assert.deepEqual(next.layout.items.get(item.id).position, [20,10,8])
    assert.deepEqual(next.layout.items.get(item.id).rotation, [4,5,6])
    assert.deepEqual(next.layout.items.get(item.id).scale, [3,2,1])
    assert.ok(next.physics.bodies[0].mass > 0)
    next.layout.remove(item.id)
    assert.equal(next.physics.bodies.length, 0)
    assert.equal(next.scene.children.length, 0)
    const last = fixture(BuildLayout, loadBuildVisual, records)
    await last.layout.restore()
    assert.equal(last.layout.items.size, 0)
})
test('unused accessor positions cannot displace an indexed GLB or enlarge its physical footprint', async () => {
    const geometry = new THREE.PlaneGeometry(4, 4)
    const source = geometry.getAttribute('position').array
    geometry.setAttribute('position', new THREE.Float32BufferAttribute([...source, 500, 700, 900], 3))
    geometry.rotateX(-Math.PI / 2)
    const visual = await prepareUploadedVisual(new THREE.Mesh(geometry))
    const {layout, physics} = fixture(BuildLayout, async () => visual)
    await layout.add({...generated,kind:'glb'}, [0,0,5])
    close(wheelHeight(physics, 0, 0), 5)
    assert.ok(physics.bodies[0].boundingRadius < 4)
})
test('a dense imported mesh has bounded convex shape complexity for real-time contacts', async () => {
    const visual = await prepareUploadedVisual(new THREE.Mesh(new THREE.SphereGeometry(1, 48, 32)))
    const {layout, physics} = fixture(BuildLayout, async () => visual)
    await layout.add({...generated,kind:'glb'}, [0,0,0])
    assert.ok(physics.bodies[0].shapes[0].vertices.length <= 128)
    close(wheelHeight(physics, 0, 0), 2)
})
test('each new placement checks access even if another instance already uses the model', async () => {
    const {layout,physics} = fixture(BuildLayout, loadBuildVisual)
    await layout.add(generated, [0,0,0])
    layout.fetchModel = async () => { throw new Error('模型无法访问') }
    await assert.rejects(layout.add(generated, [3,0,0]), /无法访问/)
    assert.equal(layout.items.size, 1)
    assert.equal(physics.bodies.length, 1)
})
test('copies share geometry and hulls but keep independent bodies and release assets after the final removal', async () => {
    let loads = 0, disposed = 0
    const {layout} = fixture(BuildLayout, async model => {
        loads++
        const visual = await loadBuildVisual(model)
        visual.children[0].geometry.addEventListener('dispose', () => disposed++)
        return visual
    })
    const [a,b] = await Promise.all([layout.add(generated, [0,0,0]), layout.add(generated, [0,10,0])])
    const first = layout.objects.get(a.id), second = layout.objects.get(b.id)
    assert.equal(loads, 1)
    assert.equal(first.visual.children[0].geometry, second.visual.children[0].geometry)
    assert.equal(first.hulls, second.hulls)
    assert.notEqual(first.body, second.body)
    assert.notEqual(first.visual, second.visual)
    layout.remove(a.id)
    assert.equal(disposed, 0)
    layout.remove(b.id)
    assert.equal(disposed, 1)
})
test('changes in separate tabs preserve independent instances including during deletion', async () => {
    const first = fixture(BuildLayout, loadBuildVisual)
    const second = fixture(BuildLayout, loadBuildVisual, first.records)
    await Promise.all([first.layout.restore(), second.layout.restore()])
    const a = await first.layout.add(generated,[1,0,0])
    const b = await second.layout.add(generated,[2,0,0])
    const third = fixture(BuildLayout, loadBuildVisual, first.records)
    await third.layout.restore()
    assert.equal(third.layout.items.size,2)
    first.layout.remove(a.id)
    await second.layout.edit(b.id,{scale:[2,2,2]})
    const next = fixture(BuildLayout, loadBuildVisual, first.records)
    await next.layout.restore()
    assert.deepEqual([...next.layout.items.keys()],[b.id])
})

test('dense mesh traversal yields to input and reuses vertex storage while preserving all axis extrema', async () => {
    const mesh = new THREE.Mesh(new THREE.SphereGeometry(2, 256, 128))
    const targets = new WeakSet()
    let allocated = 0
    const read = mesh.getVertexPosition.bind(mesh)
    mesh.getVertexPosition = (index, target) => {
        if (!targets.has(target)) {
            targets.add(target)
            allocated++
        }
        return read(index, target)
    }
    let handledInput = false
    const event = setTimeout(() => { handledInput = true }, 0)
    let hull
    try {
        hull = (await getCollisionHulls(mesh))[0]
        assert.equal(handledInput, true, 'input should run before dense mesh processing completes')
    } finally { clearTimeout(event) }
    assert.ok(allocated <= 128, 'retained a vector per rendered vertex')
    const bounds = new THREE.Box3().setFromPoints(hull.vertices)
    for (const axis of ['x', 'y', 'z']) {
        close(bounds.min[axis], -2)
        close(bounds.max[axis], 2)
    }
})

test('an aborted GLB parse disposes resources as soon as the loader returns', async t => {
    const controller = new AbortController()
    const mesh = new THREE.Mesh(new THREE.BoxGeometry(), new THREE.MeshStandardMaterial())
    const disposed = []
    mesh.geometry.addEventListener('dispose', () => disposed.push('geometry'))
    mesh.material.addEventListener('dispose', () => disposed.push('material'))
    t.mock.method(globalThis, 'fetch', async () => new Response('glTF'))
    t.mock.method(GLTFLoader.prototype, 'parseAsync', async () => {
        controller.abort()
        return {scene: mesh, scenes:[mesh, mesh.clone()]}
    })
    await assert.rejects(loadBuildVisual({kind:'glb', id:'large'}, controller.signal), {name:'AbortError'})
    assert.deepEqual(disposed.sort(), ['geometry', 'material'])
})

test('aborting a dense preview stops traversal between batches', async () => {
    const controller = new AbortController()
    const mesh = new THREE.Mesh(new THREE.SphereGeometry(2, 256, 128))
    let transformed = 0
    const read = mesh.getVertexPosition.bind(mesh)
    mesh.getVertexPosition = (index, target) => {
        transformed++
        if (transformed === 1) controller.abort()
        return read(index, target)
    }
    await assert.rejects(prepareUploadedVisual(mesh, controller.signal), {name:'AbortError'})
    assert.ok(transformed <= 4096)
})


test('an open public map drops revoked colliders and updates changed transforms while preserving unchanged bodies', async () => {
    const {layout,physics} = fixture(BuildLayout,loadBuildVisual)
    const first = await layout.add(generated,[1,0,0])
    const changed = await layout.add(generated,[2,0,0])
    const revoked = await layout.add(generated,[3,0,0])
    const firstBody = layout.objects.get(first.id).body
    const revokedBody = layout.objects.get(revoked.id).body
    await layout.loadItems([first,{...changed,position:[10,0,0]}])
    assert.equal(layout.objects.get(first.id).body,firstBody)
    assert.equal(physics.bodies.includes(revokedBody),false)
    assert.equal(layout.objects.has(revoked.id),false)
    assert.equal(layout.objects.get(changed.id).visual.position.x,10)
    assert.equal(physics.bodies.length,2)
})
