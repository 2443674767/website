import assert from 'node:assert/strict'
import test from 'node:test'
import {PerspectiveCamera, Vector3} from 'three'
import {createFlightCamera} from './camera.js'

test('each flight camera switches in place, follows the heading and avoids scenery', () => {
    const position = new Vector3(3,12,4)
    const camera = new PerspectiveCamera(55,1,.1,560)
    let barrier = false
    const view = createFlightCamera(camera, {rayIntersect: () => barrier ? {distance:2} : null})
    view.update(position,0,0)
    assert.equal(view.label,'跟随')
    assert.ok(camera.position.z > position.z + 5)
    assert.equal(view.next(),'第一人称')
    view.update(position,Math.PI/2,.016)
    assert.ok(camera.position.distanceTo(position) < 1)
    assert.ok(camera.getWorldDirection(new Vector3()).x < -.99)
    assert.equal(view.showAircraft,false)
    assert.equal(view.next(),'俯视')
    view.update(position,Math.PI/2,.016)
    assert.ok(camera.position.y > position.y + 10)
    assert.ok(camera.getWorldDirection(new Vector3()).y < -.8)
    assert.equal(view.showAircraft,true)
    barrier = true
    assert.equal(view.next(),'跟随')
    view.update(position,0,.016)
    assert.ok(camera.position.distanceTo(position) < 2)
    assert.deepEqual(position.toArray(),[3,12,4])
})
