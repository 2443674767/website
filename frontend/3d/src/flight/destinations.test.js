import test from 'node:test'
import assert from 'node:assert/strict'
import { Group, Object3D, Vector3 } from 'three'
import * as navigation from './destinations.js'

test('navigation follows the exported portal world positions and measures full 3D approach distance', () => {
    const island = new Group()
    island.position.set(10, 4, -20)
    for(const [name, x] of [['Portal_chat', 0], ['Portal_information', 50], ['Garden_Post', 1]]) {
        const marker = new Object3D()
        marker.name = name
        marker.position.set(x, 3, 0)
        island.add(marker)
    }
    const destinations = navigation.flightDestinations(island)
    assert.equal(destinations.length, 2)
    assert.equal(destinations.find(d => d.id === 'information').label, '白玉京·联系展区')
    const aircraft = new Vector3(10, 27, -20)
    let route = navigation.flightRoute(destinations, aircraft, 0, 'information')
    assert.equal(route.target.id, 'information')
    assert.equal(route.direction, '右方')
    assert.equal(route.altitude, -20)
    assert.equal(route.distance, 54)
    assert.equal(route.nearby, null)
    aircraft.y = 7
    route = navigation.flightRoute(destinations, aircraft, -Math.PI / 2, 'information')
    assert.equal(route.direction, '前方')
    assert.equal(route.nearby.id, 'chat')
    route = navigation.flightRoute(destinations, aircraft, 0)
    assert.equal(route.target.id, 'chat')
    assert.equal(route.distance, 0)
})

test('destination entry preserves map nickname and existing game, trail and exhibit routes', () => {
    assert.equal(navigation.flightDestinationURL('arcade'), '/games/')
    assert.equal(navigation.flightDestinationURL('mountain'), '/?map=default&mountain=1')
    assert.equal(navigation.flightDestinationURL('chat', '云 + 海'), '/chat/#map_nickname=%E4%BA%91+%2B+%E6%B5%B7')
    assert.equal(navigation.flightDestinationURL('information'), '/?map=default&landmark=information')
})
