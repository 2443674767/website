import assert from 'node:assert/strict'
import test from 'node:test'
import * as THREE from 'three'
import ExhibitPatrol from '../src/javascript/World/Sections/ExhibitPatrol.js'

test('the patrol stays inside the 2026 exhibit, inspects all three boards, and can resume', () =>
{
    const model = new THREE.Group()
    model.add(new THREE.Mesh(new THREE.BoxGeometry(1000, 400, 500)))
    const hip = new THREE.Bone()
    hip.name = 'HIP_FL'
    model.add(hip)
    const patrol = new ExhibitPatrol(model, 78, -30, new THREE.Texture(), false)
    const position = patrol.container.position

    const paused = position.clone()
    patrol.update(1000)
    assert.ok(position.equals(paused))
    patrol.running = true

    const inspected = new Set()
    let animated = false
    for(let frame = 0; frame < 1100; frame++)
    {
        patrol.update(1000 / 60)
        assert.ok(Math.abs(position.x - 78) <= 6.7 + 1e-8)
        assert.ok(position.y >= -34.85 && position.y <= -28.65)
        if(Math.abs(patrol.container.rotation.z - Math.PI / 2) < 1e-8 && Math.abs(position.y + 28.65) < 1e-8)
        {
            inspected.add(position.x)
        }
        animated ||= Math.abs(hip.quaternion.y) > 0.01
    }
    assert.deepEqual([...inspected].sort((a, b) => a - b), [72.5, 78, 83.5])
    assert.ok(animated)
})
