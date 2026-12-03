import assert from 'node:assert/strict'
import test from 'node:test'
import { ItemRace } from './items.js'

function setup() {
    const racers = [0, 1, 2].map(id => ({id, s: [998, 10, 45][id], lane: 0, speed: 30, item: 'pulse', shield: 0, slowed: 0}))
    return {racers, rules: new ItemRace(1000, racers)}
}
test('pulse crosses the start line, hits only nearest rival and consumes one item', () => {
    const {rules,racers} = setup()
    assert.equal(rules.use(racers[0]).target, 1)
    assert.ok(racers[1].slowed > 0)
    assert.equal(racers[2].slowed, 0)
    assert.equal(rules.use(racers[0]), null)
})
test('both drivers can defend or attack; shield absorbs one hit', () => {
    const {rules,racers} = setup()
    racers[1].item = 'shield'; rules.use(racers[1])
    assert.equal(rules.use(racers[0]).kind, 'blocked')
    assert.equal(racers[1].shield, 0)
    assert.equal(racers[1].slowed, 0)
    racers[1].item='pulse'
    assert.equal(rules.use(racers[1]).target, 2)
})
test('rear slick spares owner and other lanes, hits a following rival only once', () => {
    const {rules,racers} = setup()
    racers[1].item='slick';rules.use(racers[1])
    racers[0].lane=5;rules.cross(racers[0],998,1011)
    assert.equal(rules.traps.length,1)
    rules.cross(racers[1],0,11);assert.equal(rules.traps.length,1)
    racers[0].lane=0;rules.cross(racers[0],998,1011)
    assert.equal(rules.traps.length,0);assert.ok(racers[0].slowed>0)
})
test('pickup needs forward crossing and empty inventory, then respawns', () => {
    const {rules,racers}=setup(), gate=rules.stations[0], r=racers[0]
    r.item=null;rules.cross(r,gate.s+1,gate.s-1);assert.equal(r.item,null)
    rules.cross(r,gate.s-1,gate.s+1);assert.ok(r.item)
    r.item=null;rules.cross(r,gate.s-1,gate.s+1);assert.equal(r.item,null)
    rules.tick(10);rules.cross(r,gate.s-1,gate.s+1);assert.ok(r.item)
})
