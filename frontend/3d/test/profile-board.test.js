import test from 'node:test'
import assert from 'node:assert/strict'
import * as THREE from 'three'
import fitProfileBoard from '../src/javascript/World/Sections/fitProfileBoard.js'

test('the profile image, angled frame and three Cannon boxes resize together without modifying the shared models', () =>
{
    for(const aspect of [0.22, 1280 / 3863, 0.9, 1.25, 1.78, 6])
    {
        const plane = new THREE.Mesh(new THREE.BoxGeometry(4.6, 0.02, 2.7))
        plane.rotation.z = 0.42
        plane.position.z = 2
        const axis = new THREE.Vector3(1, 0, 0).applyQuaternion(plane.quaternion)
        const structure = new THREE.Group(), collision = new THREE.Group()
        for(const root of [structure, collision])
        {
            for(const offset of [-1, 0, 1])
            {
                const box = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1))
                box.quaternion.copy(plane.quaternion)
                box.position.copy(axis).multiplyScalar(offset)
                box.position.z = 2
                root.add(box)
            }
        }
        const shadow = new THREE.Object3D()
        shadow.name = 'floor.002'
        structure.add(shadow)
        const fit = fitProfileBoard(plane, structure, collision, { naturalWidth: 2000 * aspect, naturalHeight: 2000 })
        const width = 4.6 * plane.scale.x, height = 2.7 * plane.scale.z
        assert.ok(Math.abs(width / height - aspect) < 1e-6)
        assert.ok(width <= 8.01 && height <= 18.01)
        if(aspect < 2) assert.ok(height > 2.7)
        const panelBottom = plane.position.z + plane.geometry.boundingBox.min.z * plane.scale.z
        assert.ok(Math.abs(panelBottom - 0.65) < 1e-6)
        if(aspect === 1280 / 3863) assert.ok(Math.abs(width - 4.6) < 1e-5)
        for(const root of [fit.base, fit.collision])
        {
            for(let i = 0; i < 3; i++)
            {
                const part = root.children[i]
                assert.ok(part.scale.z > 0)
                assert.ok(part.position.z >= -5)
                assert.ok(Math.abs(part.position.dot(axis) - (i - 1) * plane.scale.x) < 1e-6)
            }
        }
        assert.deepEqual(fit.base.children.at(-1).scale.toArray(), [1, 1, 1])
        assert.deepEqual(collision.children[0].scale.toArray(), [1, 1, 1])
    }
})
