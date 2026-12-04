import assert from 'node:assert/strict'
import test from 'node:test'
import CANNON from 'cannon'
import * as THREE from 'three'
import * as arrivals from '../src/javascript/World/LandmarkArrival.js'
import SectionStream from '../src/javascript/World/SectionStream.js'

test('a raised and rotated Konami guide keeps the entrance in front of the code', () => {
    const group = new THREE.Group()
    group.position.set(10,20,3)
    group.rotation.z = Math.PI / 2
    const label = new THREE.Object3D()
    label.position.set(2,0,1)
    group.add(label)
    const world = {sections:{}, easterEggs:{konamiCode:{label}}}
    const [x,y,z,,,qz,qw] = arrivals.landmarkPose(world,'konami')
    assert.deepEqual([x,y,z],[12.5,22,4.8])
    assert.ok(Math.abs(1 - 2*qz*qz + 1) < 1e-8 && Math.abs(2*qz*qw) < 1e-8)
})

test('a moved bowling entrance waits for every barrier its chassis overlaps before parking', async () => {
    const container = new THREE.Object3D()
    container.position.set(50,50,7)
    container.rotation.z = Math.PI / 2
    const car = {chassis:{body:new CANNON.Body(),shape:new CANNON.Box(new CANNON.Vec3(1,.5,.6))}}
    const time = {on(){},elapsed:0}
    const physics = {car,world:new CANNON.World(),time}
    const loads = new Map()
    const stream = new SectionStream({physics,time,status:{},resources:{
        loadGroup(name) { return new Promise(resolve => loads.set(name, resolve)) }
    }})
    const world = {stream,physics,sections:{}}
    stream.add('playground','球场',[-57,-19,-53,-9],() => {
        world.sections.playground = {bowling:{resetArea:{position:new THREE.Vector2(50,50),container}}}
    })
    stream.add('projects','展台',[49,60,40,60],()=>{})
    stream.add('information','展区',[50.4,60,45,65],()=>{})
    stream.add('wigs','彩蛋',[-3,3,77,83],()=>{})
    assert.equal(typeof arrivals.prepareLandmarkArrival,'function')
    let landed = false
    const arrival = arrivals.prepareLandmarkArrival(world,'playground').then(pose => { landed = true; return pose })
    stream.update(0)
    loads.get('playground')()
    await new Promise(resolve => setImmediate(resolve))
    stream.update(16)
    assert.deepEqual([...loads.keys()].sort(),['information','playground','projects'])
    loads.get('projects')()
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(landed,false)
    loads.get('information')()
    const [x,y,z,,,qz,qw] = await arrival
    assert.deepEqual([x,y,z],[50,50,7.8])
    assert.ok(Math.abs(2*qz*qw + 1) < 1e-8)
    assert.equal(physics.world.bodies.length,1)
})
