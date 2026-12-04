import assert from 'node:assert/strict'
import test from 'node:test'
import MapVisits from '../src/javascript/World/MapVisits.js'

test('parking restores the matching map, suppresses idle writes, and sequences the final save', async () => {
    const body = {position:{x:0,y:0,z:1},quaternion:{x:0,y:0,z:0,w:1}}
    const sharedCars = {place(body,pose) { [body.position.x,body.position.y,body.position.z] = pose }}
    const events = new EventTarget()
    const writes = []
    const send = async (url,options) => {
        writes.push(JSON.parse(options.body))
        return {ok:true,json:async () => ({lease:'token'})}
    }
    const visits = new MapVisits({physics:{car:{chassis:{body}}},sharedCars,time:{on(){}}},send,events,events)
    await visits.enter('m',{mapId:'m',position:[4,5,1],quaternion:[0,0,0,1]})
    assert.deepEqual(visits.restoredPose,[4,5,1,0,0,0,1])
    await visits.flush()
    assert.equal(writes.length,1)
    body.position.x = 7
    await visits.flush()
    assert.deepEqual(writes.at(-1),{mapId:'m',position:[7,5,1],quaternion:[0,0,0,1],lease:'token',seq:1})
    await visits.enter('other',{mapId:'m',position:[9,5,1],quaternion:[0,0,0,1]})
    assert.equal(visits.restoredPose,null)
})
