import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import CANNON from 'cannon'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import Physics from '../src/javascript/World/Physics.js'
import createCourtyardDecorations from '../src/javascript/World/Sections/courtyardDecorations.js'

const information = new URL('../static/models/information/static/', import.meta.url)

async function readInformationModel()
{
    const model = await readFile(new URL('base.glb', information))
    return JSON.parse(model.toString('utf8', 20, 20 + model.readUInt32LE(12)))
}

test('the exhibit row fits between the walls and the road runs under both gatehouses', async () =>
{
    const json = await readInformationModel()
    const row = json.asset.extras?.contactExhibit
    assert.ok(row?.capacity >= 10)
    const [south, north] = [...row.gates].sort((a, b) => a.y - b.y)
    assert.ok(south.y < row.interactionY && row.interactionY < north.y)

    const bytes = await readFile(new URL('collision.glb', information))
    const gltf = await new GLTFLoader().parseAsync(bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength), '')
    const world = new CANNON.World()
    Physics.prototype.addObjectFromThree.call({ world, materials: { items: {} } }, {
        meshes: gltf.scene.children, offset: new CANNON.Vec3(), mass: 0
    })
    const decorations = createCourtyardDecorations(row.gates)
    assert.ok(decorations.base.children[0].geometry.hasAttribute('color'))
    Physics.prototype.addObjectFromThree.call({ world, materials: { items: {} } }, {
        meshes: decorations.collision.children, offset: new CANNON.Vec3(), mass: 0
    })

    const ray = (from, to) => world.raycastClosest(from, to, {}, new CANNON.RaycastResult())
    for(const x of [row.roadX - 0.6, row.roadX + 0.6])
    {
        for(const z of [0.2, 1.2])
        {
            assert.equal(ray(new CANNON.Vec3(x, south.y - 3, z), new CANNON.Vec3(x, north.y + 3, z)), false)
        }
    }
    for(const gate of [south, north])
    {
        assert.equal(gate.x, row.roadX)
        assert.ok(ray(new CANNON.Vec3(gate.x, gate.y, 1.5), new CANNON.Vec3(gate.x, gate.y, gate.deckZ + 2)))
    }
    for(let i = 0; i < row.capacity; i++)
    {
        const x = row.firstX + i * row.spacing
        const at = y => new CANNON.Vec3(x, y, 0.45)
        assert.equal(ray(at(row.interactionY - 0.9), at(row.interactionY + 0.9)), false)
        assert.ok(ray(at(row.interactionY), at(north.y + 5)))
        assert.ok(ray(at(row.interactionY), at(south.y - 5)))
    }
    for(const gate of row.gates)
    {
        const entryY = gate.y + (gate.name === 'north' ? 2.3 : -2.3)
        for(const side of [-1, 1])
        {
            const x = gate.x + side * 4.25
            assert.ok(ray(new CANNON.Vec3(x, entryY, 1.6), new CANNON.Vec3(x, entryY, 0)))
        }
    }
})

test('each side of both gates carries an upright right-to-left inscription', async () =>
{
    const model = await readInformationModel()
    const court = model.asset.extras.contactExhibit
    assert.equal(court.gateInscription?.text, '大好河山')
    const lettering = model.nodes.filter(node => node.extras?.text === '大好河山')
    for(const gate of court.gates)
    {
        for(const face of ['Exterior', 'Courtyard'])
        {
            const sides = lettering.filter(node => node.extras.gate === gate.name && node.extras.face === face)
            assert.equal(sides.length, 1)
            const [node] = sides
            assert.ok(model.meshes[node.mesh].primitives.length > 0)
            assert.equal(node.extras.viewerLeftToRight, '山河好大')
            assert.ok((node.scale ?? [1, 1, 1]).every(scale => scale > 0))
            const rotation = new CANNON.Quaternion(...(node.rotation ?? [0, 0, 0, 1]))
            const outward = rotation.vmult(new CANNON.Vec3(0, -1, 0))
            const north = (gate.name === 'north') === (face === 'Exterior')
            assert.ok(outward.almostEquals(new CANNON.Vec3(0, north ? 1 : -1, 0)))
        }
    }
})
