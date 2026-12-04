import test from 'node:test'
import assert from 'node:assert/strict'
import * as THREE from 'three'
import CANNON from 'cannon'
import { NativeScenery } from '../src/build/native-scenery.js'

test('a streamed compound model applies the saved position to rendering, collisions and drive-in areas exactly once', () => {
    const physics = new CANNON.World()
    const scenery = new NativeScenery(physics)
    const data = {id:'site',position:[11,5,2],rotation:[0,0,0],scale:[1,1,1]}
    scenery.load([data])
    const visual = new THREE.Group()
    visual.position.set(3,2,0)
    const body = new CANNON.Body({mass:0, position:new CANNON.Vec3(3,2,1)})
    const area = {container:new THREE.Group(), position:new THREE.Vector2(3,-1)}
    area.container.position.set(3,-1,0)
    scenery.add('site','书架',{roots:[visual], bodies:[body], areas:[area]})
    scenery.load([data])
    assert.deepEqual(visual.position.toArray(),[11,5,2])
    assert.deepEqual(body.position.toArray(),[11,5,3])
    assert.deepEqual(area.position.toArray(),[11,2])
    assert.deepEqual(area.container.position.toArray(),[11,2,2])
    assert.ok(body.aabbNeedsUpdate)
    const failure = () => { throw new Error('save failed') }
    assert.throws(() => scenery.edit('site',[0,1,2],failure),/save failed/)
    assert.deepEqual(visual.position.toArray(),[11,5,2])
    scenery.load([])
    assert.deepEqual(visual.position.toArray(),[3,2,0])
    assert.deepEqual(body.position.toArray(),[3,2,1])
    assert.deepEqual(area.position.toArray(),[3,-1])
})

test('moving a pushed prop establishes a new collision reset position', () => {
    const scenery = new NativeScenery(new CANNON.World())
    const body = new CANNON.Body({mass:1,position:new CANNON.Vec3(4,5,1)})
    const container = new THREE.Group()
    container.position.copy(body.position)
    const origin = {position:body.position.clone(),quaternion:body.quaternion.clone()}
    scenery.add('ball','保龄球',{roots:[],objects:[{container,collision:{body,origin}}]})
    body.position.set(10,12,4)
    body.velocity.set(3,0,0)
    const records = []
    scenery.edit('ball',[8,2,1], (...record) => records.push(record))
    assert.equal(records[0][0], null)
    assert.deepEqual(origin.position.toArray(),[8,2,1])
    assert.deepEqual(body.position.toArray(),[8,2,1])
    assert.deepEqual(body.velocity.toArray(),[0,0,0])
    assert.deepEqual(container.position.toArray(),[8,2,1])
    scenery.edit('ball',[8,2,1], (...record) => records.push(record))
    assert.equal(records.length,1)
})
