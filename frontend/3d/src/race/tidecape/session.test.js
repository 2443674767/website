import { readFileSync } from 'node:fs'
import test from 'node:test'
import assert from 'node:assert/strict'
import { RaceSession } from './session.js'

const route=JSON.parse(readFileSync(new URL('./assets/route.json',import.meta.url),'utf8'))
test('two independent human inputs, two-way item interaction, and same-segment recovery',()=>{
    const game=new RaceSession(route,2)
    const gas={gas:true,brake:false,turn:0}, idle={gas:false,brake:false,turn:0}
    // Steer both test cars into the same lane so the rear pad intercepts P1.
    const first=game.racers[0],second=game.racers[1],delta=second.lane-first.lane
    const [tx,ty]=first.car.geom[first.car.i]
    first.car.x-=ty*delta;first.car.y+=tx*delta;first.car.off=second.lane;first.lane=second.lane
    game.use(0)
    assert.ok(game.racers[1].slowed>0)
    game.use(1)
    for(let i=0;i<180;i++)game.step(1/120,[gas,idle])
    assert.ok(game.racers[0].slowed>0)
    assert.ok(game.racers[0].speed>game.racers[1].speed)
    const previous=game.racers[0].s
    game.reset(0)
    assert.ok(Math.abs(game.racers[0].s-previous)<4.2)
    assert.equal(game.racers[0].speed,0)
})
test('all four racers finish a timed lap over the revised terrain with item interactions',()=>{
    const events=new Set()
    const game=new RaceSession(route,0,e=>events.add(e.kind))
    for(let n=0;n<120*350;n++){
        game.step(1/120,[])
        if(game.racers.every(r=>r.car.last>0))break
    }
    for(const r of game.racers)assert.ok(r.car.last>=275 && r.car.last<=330)
    for(const kind of ['hit','used','blocked','pickup','lap'])assert.ok(events.has(kind))
})
test('human fastest-lap challenges pass all five sectors in order and exclude CPU cars', async () => {
    const { autoDrive } = await import('./opponents.js')
    const checkpoints = []
    const session = new RaceSession(route, 1, event => {
        if (event.kind === 'sector') {
            assert.equal(event.actor, 0)
            checkpoints.push(event.gate)
        }
        if (event.kind === 'lap' && event.actor === 0) checkpoints.push(event.time ? 6 : 0)
    })
    for (let i = 0; i < 120 * 350 && checkpoints.at(-1) !== 6; i++) {
        session.step(1 / 120, [autoDrive(session.racers[0])])
    }
    assert.deepEqual(checkpoints, [0, 1, 2, 3, 4, 5, 6])
})
