import assert from 'node:assert/strict'
import test from 'node:test'
import { mapProjection, places } from '../src/javascript/World/MapLayout.js'
import MapOverview from '../src/javascript/World/MapOverview.js'

test('north is up, east is right, and the world axes have the same scale', () =>
{
    const map = mapProjection(180, 104, false, [])
    assert.ok(map.x(places.projects.x) > map.x(places.crossroads.x))
    assert.ok(map.y(places.intro.y) < map.y(places.crossroads.y))
    assert.ok(Math.abs((map.x(10) - map.x(0)) - (map.y(0) - map.y(10))) < 1e-10)
})

test('the full overview includes both easter eggs and cars outside the authored scenery', () =>
{
    const vehicles = [{ x: 700, y: -640 }, { x: -308, y: 410 }]
    for(const [width, height] of [[330, 500], [750, 340]])
    {
        const map = mapProjection(width, height, true, vehicles)
        for(const { x, y } of [...Object.values(places), ...vehicles])
        {
            assert.ok(map.x(x) >= 21.99 && map.x(x) <= width - 21.99)
            assert.ok(map.y(y) >= 21.99 && map.y(y) <= height - 21.99)
        }
    }
})

test('the grid keeps a positive scale in a short expanded viewport', () =>
{
    for(const height of [36, 40, 44])
        assert.ok(mapProjection(300, height, true, []).scale > 0)
})

test('overlapping painted markers cycle by visitor, and clicks on the map title pass through', () =>
{
    const overview = Object.create(MapOverview.prototype)
    overview.draw = () => {}
    const view = {
        canvas: { getBoundingClientRect: () => ({ left: 10, top: 50, width: 140, height: 80 }) },
        markers: [{ id: 'a', x: 28, y: 18 }, { id: 'b', x: 28, y: 18 }],
        self: { id: 'self', x: 28, y: 18 }
    }
    const tap = { clientX: 38, clientY: 68, pointerType: 'touch' }
    for(const id of ['self', 'a', 'b', 'self'])
    {
        assert.ok(overview.pick(view, tap))
        assert.equal(overview.selectedId, id)
    }
    assert.equal(overview.pick(view, { ...tap, clientY: 46 }), false)
})

test('selection follows the visitor ID through movement and departure', () =>
{
    const overview = Object.create(MapOverview.prototype)
    overview.draw = () => {}
    overview.world = { sharedCars: { profile: { id: 'me' } } }
    overview.selectedId = 'visitor'
    overview.updatePlayers([{ id: 'visitor', x: 17, y: -20 }])
    overview.updatePlayers([{ id: 'other', x: 17, y: -20 }, { id: 'visitor', x: 32, y: 3 }])
    assert.equal(overview.selectedId, 'visitor')
    overview.updatePlayers([{ id: 'other', x: 32, y: 3 }])
    assert.equal(overview.selectedId, null)
})

test('the mountain marker opens the game from the expanded map and gives nearby cars priority', () =>
{
    const overview = Object.create(MapOverview.prototype)
    overview.draw = () => {}
    overview.map = mapProjection(500, 400, true, [])
    const view = {
        canvas: { getBoundingClientRect: () => ({ left: 10, top: 20, width: 500, height: 400 }) },
        markers: []
    }
    overview.large = view
    let entries = 0
    overview.enterMountain = () => { entries++ }
    const x = overview.map.x(-9), y = overview.map.y(-24)
    const tap = { clientX: 10 + x, clientY: 20 + y, pointerType: 'mouse' }
    assert.equal(overview.pick({ ...view }, tap), false)
    assert.equal(overview.pick(view, tap), true)
    assert.equal(entries, 1)
    view.markers.push({ id: 'visitor', x, y })
    assert.equal(overview.pick(view, tap), true)
    assert.equal(overview.selectedId, 'visitor')
    assert.equal(entries, 1)
})
