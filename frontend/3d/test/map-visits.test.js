import assert from 'node:assert/strict'
import test from 'node:test'
import CANNON from 'cannon'
import SharedCars from '../src/javascript/World/SharedCars.js'
import MapVisits, {MapVisitWriter} from '../src/javascript/World/MapVisits.js'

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

test('a read-only visit leaves parking unclaimed on ticks and page resume', async () => {
    const events = new EventTarget()
    let writes = 0
    const visits = new MapVisits({time:{on(){}}}, () => { writes++ }, events, events)
    await visits.enter('default', null, false)
    visits.resume()
    await visits.flush()
    events.dispatchEvent(new Event('pagehide'))
    assert.equal(writes,0)
})

test('a driver can claim an old parking position until issuing the first driving input', async () => {
    const events = new EventTarget()
    const writes = []
    let tick
    const world = {time:{on(_, callback){tick = callback}}, controls:{actions:{}},
        physics:{car:{chassis:{body:{position:{x:0,y:0,z:1},quaternion:{x:0,y:0,z:0,w:1}}}}}}
    const visits = new MapVisits(world, async (_, request) => {
        writes.push(JSON.parse(request.body))
        return {ok:true,json:async () => ({lease:'new'})}
    }, events, events)
    await visits.enter('default', null, true, true)
    tick()
    visits.resume()
    await visits.flush()
    assert.equal(writes.length,0)
    world.controls.actions.up = true
    tick()
    assert.equal(writes.length,1)
    assert.equal(writes[0].mapId,'default')
})

test('leaving a moving aircraft during its initial lease claim saves the final pose', async () => {
    let altitude = 2
    let grant
    const claimed = new Promise(resolve => { grant = resolve })
    const rows = []
    const writer = new MapVisitWriter(() => [3,4,altitude,0,0,0,1], async (_, options) => {
        rows.push(JSON.parse(options.body))
        if (rows.length === 1) await claimed
        return {ok:true, json:async () => ({lease:'flight-lease'})}
    })
    writer.start('sky')
    altitude = 9
    const exit = writer.flush()
    grant()
    await exit
    assert.deepEqual(rows.map(row => [row.mapId,row.position,row.lease,row.seq]), [
        ['sky',[3,4,2],'',0], ['sky',[3,4,9],'flight-lease',1]
    ])
})

test('explicit arrivals park guests and signed-in drivers at the interaction even with legacy parking', async () => {
    const target = [-23,-30,.8,0,0,1,0]
    for (const signedIn of [true,false]) {
        const events = new EventTarget()
        const body = new CANNON.Body({mass:1})
        const sharedCars = {place:SharedCars.prototype.place}
        const writes = []
        const visits = new MapVisits({physics:{car:{chassis:{body}}}, sharedCars, time:{on(){}}}, async (_, options) => {
            writes.push(JSON.parse(options.body))
            return {ok:true,json:async () => ({lease:'lease'})}
        }, events, events)
        await visits.enter('default',{mapId:'default',position:[3,4,5],quaternion:[0,0,0,1]},signedIn,true,target)
        assert.deepEqual(visits.readPose(), target)
        assert.equal(writes.length, signedIn ? 1 : 0)
        if (signedIn) assert.deepEqual(writes[0].position, [-23,-30,.8])
    }
})
