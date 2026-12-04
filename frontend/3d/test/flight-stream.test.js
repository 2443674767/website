import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { BoxGeometry, Group, Mesh, MeshBasicMaterial, Sphere, Vector3 } from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { MeshoptDecoder } from 'three/addons/libs/meshopt_decoder.module.js'
import { createIslandStream, disposeObjects } from '../src/flight/islandStream.js'
import groups from '../src/javascript/resourceGroups.js'

const files = JSON.parse(await readFile(new URL('../model-files.json', import.meta.url)))
const library = JSON.parse(await readFile(new URL('../../../deploy/model-library.json', import.meta.url)))
const loader = new GLTFLoader().setMeshoptDecoder(MeshoptDecoder)
const read = path => readFile(new URL('../static/' + path, import.meta.url))
const parse = async bytes => (await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset+bytes.length), '')).scene

test('signed island chunks reconstruct the complete author model and the gate needs only two nearby chunks', async () => {
    const original = await read('models/sky-islands/islands.glb')
    assert.equal(createHash('sha256').update(original).digest('hex'), library['models/sky-islands/islands.glb'])
    const blend = await readFile(new URL('../resources/sky-islands/Meridian_Archipelago.blend', import.meta.url))
    assert.equal(createHash('sha256').update(blend).digest('hex'), library['sky-islands/Meridian_Archipelago.blend'])
    const authored = await parse(original)
    const downloaded = new Map()
    const decoded = async name => {
        const bytes = await read(files[name])
        downloaded.set(name, bytes.length)
        assert.equal(createHash('sha256').update(bytes).digest('hex'), library[files[name]])
        return parse(bytes)
    }
    const overview = await decoded('skyFlightOverview')
    for(const anchor of authored.children.filter(node => !node.isMesh)) {
        assert.deepEqual(overview.getObjectByName(anchor.name)?.position.toArray(), anchor.position.toArray())
    }
    const proxies = overview.children.filter(node => node.isMesh)
    assert.deepEqual(proxies.map(n => n.name).sort(), groups.flightChunks.map(x => x.name).sort())
    const meshNames = []
    const stream = createIslandStream(overview, async name => {
        const detail = await decoded(name)
        for(const mesh of detail.children) {
            const source = authored.getObjectByName(mesh.name)
            assert.deepEqual(mesh.matrix.toArray(), source.matrix.toArray())
            for(const attr of ['position','normal','color']) {
                assert.deepEqual(mesh.geometry.attributes[attr].array, source.geometry.attributes[attr].array)
            }
            assert.deepEqual(mesh.geometry.index.array, source.geometry.index.array)
            meshNames.push(mesh.name)
        }
        return detail
    })
    const spawn = overview.getObjectByName('Spawn_Player').position
    await stream.prepare(spawn)
    const visible = proxies.filter(n => !n.visible).map(n => n.name).sort()
    assert.deepEqual(visible,['skyChunkIntro','skyChunkLaunchCay'])
    for(let i=0; i<120; i++) stream.update(spawn)
    assert.equal(downloaded.size, 3)
    const drone = await read(files.skyDrone)
    assert.equal(createHash('sha256').update(drone).digest('hex'), library[files.skyDrone])
    const aircraft = await parse(drone)
    assert.ok(aircraft.getObjectByName('Petrel_Airframe')?.isMesh)
    for(const rotor of ['FL','FR','RL','RR']) assert.ok(aircraft.getObjectByName('Rotor_' + rotor)?.isMesh)
    disposeObjects(aircraft)
    const droneBytes = drone.length
    const transferred = () => [...downloaded.values()].reduce((sum, bytes) => sum + bytes, droneBytes)
    assert.ok(transferred() < 500_000)
    assert.ok(transferred() < (original.length + droneBytes) * .1)
    // An independently restored pilot at each island prepares that local sector.
    for(const proxy of proxies) {
        const position = new Vector3().fromArray(proxy.userData.min).lerp(new Vector3().fromArray(proxy.userData.max), .5)
        await stream.prepare(position)
        assert.equal(proxy.visible, false)
    }
    assert.deepEqual(new Set(meshNames), new Set(authored.children.filter(n => n.isMesh).map(n=>n.name)))
    assert.ok(transferred() < (original.length + droneBytes) * .65)
    stream.dispose()
    assert.ok(proxies.every(node => node.visible))
    disposeObjects(overview)
    disposeObjects(authored)
})

test('nearby requests are bounded, can retry and stop a pilot on delayed collision geometry', async t => {
    const overview = new Group(), jobs = []
    const clock = t.mock.method(performance, 'now', () => 100)
    for(let i=0; i<3; i++) {
        const proxy = new Mesh(new BoxGeometry(), new MeshBasicMaterial())
        proxy.name = 'island' + i
        proxy.userData = {min:[10+i*2,0,0], max:[11+i*2,2,2]}
        overview.add(proxy)
    }
    const stream = createIslandStream(overview, (name, signal) => new Promise((resolve,reject) => {
        jobs.push({name, signal, resolve, reject})
    }))
    const pilot = new Vector3(3,1,1)
    stream.update(pilot)
    stream.update(pilot)
    assert.deepEqual(jobs.map(job => job.name), ['island0','island1'])
    const body = new Sphere(new Vector3(9.5,1,1), 1)
    const hit = stream.sphereIntersect(body)
    assert.deepEqual(hit.normal.toArray(),[-1,0,0])
    assert.equal(hit.depth,.5)
    assert.equal(stream.readyAt(new Vector3(10,1,1),1), false)
    jobs[0].reject(Error('temporary loss'))
    await new Promise(resolve => setImmediate(resolve))
    stream.update(pilot)
    assert.equal(jobs[2].name, 'island2')
    jobs[2].resolve(new Group())
    await new Promise(resolve => setImmediate(resolve))
    stream.update(pilot)
    assert.equal(jobs.length,3)
    clock.mock.mockImplementation(() => 2000)
    stream.update(pilot)
    assert.equal(jobs[3].name,'island0')
    stream.update(new Vector3(1000,0,0))
    assert.ok(jobs[1].signal.aborted && jobs[3].signal.aborted)
    for(const job of [jobs[1],jobs[3]]) job.resolve(new Group())
    await new Promise(resolve => setImmediate(resolve))
    assert.ok(overview.children.every(n => n.visible))
    stream.dispose()
    disposeObjects(overview)
})
