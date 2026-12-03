import test from 'node:test'
import assert from 'node:assert/strict'
import * as blog from '../src/javascript/blogClient.js'

const book = (id, state = 'pending', result = '') => ({ id, title: `需求 ${id}`, state, result })
const response = (items, next = 0) => ({ items, next })

test('older shelves follow the server cursor and refresh the selected book in place', async () => {
    assert.equal(typeof blog.RequirementCatalog, 'function')
    const latest = response([book(9), book(7)], 7)
    let older = response([book(5), book(3)])
    const catalog = new blog.RequirementCatalog(async before => before === 7 ? older : latest)
    await catalog.load()
    await catalog.older()
    catalog.select(3)
    older = response([book(5), book(3, 'finished', '验收通过，已发布。')])
    await catalog.load()
    assert.deepEqual(catalog.selected, book(3, 'finished', '验收通过，已发布。'))
    await catalog.newer()
    assert.deepEqual(catalog.page, latest)
})

test('incoming titles do not displace a book being read during polling', async () => {
    assert.equal(typeof blog.RequirementCatalog, 'function')
    let latest = response([book(9), book(7)], 7)
    const catalog = new blog.RequirementCatalog(async before => before === 8 ? response([book(7, 'started'), book(5)], 5) : latest)
    await catalog.load()
    catalog.select(7)
    latest = response([book(13), book(11)], 11)
    await catalog.load()
    assert.deepEqual(catalog.selected, book(7, 'started'))
    await catalog.newer()
    assert.deepEqual(catalog.page, latest)
})

test('failed pagination leaves the last successful shelf and its navigation intact', async () => {
    assert.equal(typeof blog.RequirementCatalog, 'function')
    const latest = response([book(7)], 7)
    let offline = true
    const catalog = new blog.RequirementCatalog(async before => {
        if(before && offline) throw new Error('offline')
        return before ? response([]) : latest
    })
    await catalog.load()
    await assert.rejects(catalog.older(), /offline/)
    assert.deepEqual(catalog.page, latest)
    offline = false
    await catalog.older()
    assert.deepEqual(catalog.page, response([]))
    await catalog.newer()
    assert.deepEqual(catalog.page, latest)
})

test('pending and confirmed titles share a tier, and each later state has its own physical tier', async t => {
    const {default: Shelf} = await import('../src/javascript/World/Sections/RequirementShelf.js')
    const context = new Proxy({ measureText: () => ({ width: 10 }) }, { get: (ctx, key) => ctx[key] || (() => {}) })
    const previous = globalThis.document
    globalThis.document = { createElement: () => ({ getContext: () => context }) }
    t.after(() => { globalThis.document = previous })
    const shelf = new Shelf({ x: 0, y: 0, camera: {}, physics: {world: {addBody() {}}}, areas: {add: area => area}, time: {on() {}} })
    const items = [book(9, 'finished'), book(8, 'queued'), book(7, 'pending'), book(6, 'started')]
    shelf.display(items)
    const [done, queued, pending, started] = shelf.slots.map(slot => slot.book.position.z)
    assert.equal(queued, pending)
    assert.ok(pending > started && started > done)
    for(const state of ['pending', 'started', 'finished']) {
        shelf.display(Array.from({length: 6}, (_, i) => book(20 - i, state)))
        const books = shelf.slots.map(({ book }) => {
            book.geometry.computeBoundingBox()
            return book.geometry.boundingBox.clone().translate(book.position)
        })
        for(let i = 1; i < books.length; i++) {
            assert.equal(books[i].min.z, books[0].min.z)
            assert.ok(books[i - 1].max.x < books[i].min.x)
        }
    }
})

test('cabinet, collider and parking zone occupy the same landmark independently of the bookshop', async t => {
    const THREE = await import('three')
    const CANNON = (await import('cannon')).default
    const {default: Shelf} = await import('../src/javascript/World/Sections/RequirementShelf.js')
    const ctx = new Proxy({measureText: () => ({width: 10})}, {get: (target, name) => target[name] || (() => {})})
    const saved = globalThis.document
    globalThis.document = {createElement: () => ({getContext: () => ctx})}
    t.after(() => {globalThis.document = saved})
    const world = new CANNON.World()
    const {places} = await import('../src/javascript/World/MapLayout.js')
    const options = {...places.requirements, camera: {}, physics: {world}, areas: {add: area => area}, time: {on() {}}}
    const shelf = new Shelf(options)
    const center = new THREE.Vector3(options.x, options.y, 0)
    assert.ok(shelf.container.getWorldPosition(new THREE.Vector3()).distanceTo(center) < 0.01)
    // Empty space outside the enclosure's curved top corners should pass scene taps through.
    shelf.container.updateMatrixWorld(true)
    const frontHit = (x, z) => {
        const origin = shelf.container.localToWorld(new THREE.Vector3(x, -2, z))
        const direction = new THREE.Vector3(0, 1, 0).applyQuaternion(shelf.container.quaternion)
        return new THREE.Raycaster(origin, direction).intersectObject(shelf.container, true).find(hit => hit.object.visible)
    }
    assert.ok(frontHit(0, 5.48))
    assert.ok(!frontHit(4.16, 5.48))
    const [body] = world.bodies
    assert.ok(body && body.mass === 0)
    assert.equal(body.position.x, center.x)
    assert.equal(body.position.y, center.y)
    const parking = shelf.area.position
    const local = shelf.container.worldToLocal(new THREE.Vector3(parking.x, parking.y, 0))
    assert.ok(Math.abs(local.x) < 1 && local.y < -2 && local.y > -6)
    assert.ok(shelf.container.getObjectByName('需求书架'))
    assert.equal(shelf.container.getObjectByName('提需求')?.userData.chatHref, '/chat/#development')
    shelf.display([book(34)])
    assert.equal(shelf.slots[0].book.userData.chatHref, '/chat/#development/34')
    shelf.display([])
    assert.equal(shelf.slots[0].book.userData.chatHref, undefined)
})

test('version and state filters apply on both sides of a pagination boundary', async () => {
    const seen = []
    const catalog = new blog.RequirementCatalog(async (before, filters) => {
        seen.push([before, filters?.version, filters?.state])
        return response([book(before ? 3 : 7)], before ? 0 : 7)
    }, null, {state: 'finished', version: '0.0.65'})
    await catalog.load()
    await catalog.older()
    await catalog.newer()
    assert.deepEqual(seen, [[0,'0.0.65','finished'], [7,'0.0.65','finished'], [0,'0.0.65','finished']])
})

test('filtered requests ask the server for older results and the complete version directory', async t => {
    const saved = globalThis.fetch
    t.after(() => {globalThis.fetch = saved})
    const result = {items: [book(3, 'finished', '已发布')], next: 0, versions: ['0.0.66','0.0.65']}
    globalThis.fetch = async path => {
        const url = new URL(path, 'http://localhost')
        assert.equal(url.pathname, '/chat/api/requirements')
        assert.equal(url.searchParams.get('before'), '4')
        assert.equal(url.searchParams.get('version'), '0.0.65')
        assert.equal(url.searchParams.get('state'), 'finished')
        return {ok: true, json: async () => result}
    }
    assert.deepEqual(await blog.requirementPage(4, {state: 'finished', version: '0.0.65'}), result)
})

test('release groups use the full server version order and keep unversioned results discoverable', () => {
    assert.equal(typeof blog.groupRequirements, 'function')
    const groups = blog.groupRequirements([
        {...book(9, 'finished'), version: '0.0.9'}, book(8, 'finished'),
        {...book(7, 'finished'), version: '0.0.10'}, book(6, 'pending'), book(5, 'started')
    ], ['0.0.10','0.0.9'])
    assert.deepEqual(groups.map(g => [g.label, g.items.map(item => item.id)]), [
        ['待确认', [6]], ['进行中', [5]], ['v0.0.10', [7]], ['v0.0.9', [9]], ['未记录版本', [8]]
    ])
})

test('an all-finished API page uses newest release shelves and preserves incoming order in the older group', async t => {
    const {default: Shelf} = await import('../src/javascript/World/Sections/RequirementShelf.js')
    const saved = globalThis.document
    globalThis.document = {createElement: () => {
        const lines = []
        const context = new Proxy({measureText: text => ({width: text.length * 22}), fillText: text => lines.push(text)},
            {get: (ctx, key) => ctx[key] || (() => {})})
        return {lines, getContext: () => context}
    }}
    t.after(() => {globalThis.document = saved})
    const shelf = new Shelf({x: 0, y: 0, camera: {}, physics: {world: {addBody() {}}}, areas: {add: area => area}, time: {on() {}}})
    const versions = ['0.0.69','0.0.68','0.0.67','0.0.66']
    const entries = [1,0,3,2,0,1].map((v, i) => ({...book(41-i, 'finished'), version: versions[v]}))
    shelf.display(entries, null, versions)
    const slots = shelf.slots.map(s => s.book)
    assert.deepEqual(slots.map(s => s.userData.chatHref), entries.map(e => '/chat/#development/' + e.id))
    assert.ok(slots[1].position.z > slots[0].position.z && slots[0].position.z > slots[2].position.z)
    assert.equal(slots[2].position.z, slots[3].position.z)
    assert.ok(slots[2].position.x < slots[3].position.x)
    const labels = ['v0.0.69','v0.0.68','更早版本'].map(text => shelf.container.getObjectByName(text))
    assert.ok(labels.every(face => face?.visible))
    const cached = labels.map(face => face.material.map.version)
    shelf.display(entries.map(e => ({...e})), null, [...versions])
    assert.deepEqual(labels.map(face => face.material.map.version), cached)

    const version = '0.0.69-candidate-with-a-long-release-identifier.12345'
    shelf.display(entries.map(e => ({...e, version})), null, [version])
    assert.deepEqual(slots.map(s => s.position.z), [slots[0].position.z, slots[0].position.z, slots[2].position.z, slots[2].position.z, slots[4].position.z, slots[4].position.z])
    assert.ok(slots[0].position.z > slots[2].position.z && slots[2].position.z > slots[4].position.z)
    const longLabel = shelf.container.getObjectByName('v' + version)
    assert.ok(longLabel?.visible)
    assert.ok(longLabel.material.map.image.lines.join('').endsWith('v' + version))
    shelf.display([{...entries[0], version}], null, [version])
    assert.equal(shelf.container.getObjectsByProperty('name', 'v' + version).filter(face => face.visible).length, 1)
    shelf.display([])
    assert.equal(shelf.container.getObjectsByProperty('name', 'v' + version).filter(face => face.visible).length, 0)
})

test('the reading view pairs each wide cover with its release on a separate tier', async t => {
    const {default: Shelf} = await import('../src/javascript/World/Sections/RequirementShelf.js')
    const saved = globalThis.document
    globalThis.document = {createElement: () => {
        const lines = []
        const ctx = {measureText: text => ({width: Array.from(text).length * 60}), fillText: text => lines.push(text), fillRect() {}}
        return {lines, getContext: () => ctx}
    }}
    t.after(() => { globalThis.document = saved })
    const shelf = new Shelf({x: 0, y: 0, camera: {}, physics: {world: {addBody() {}}}, areas: {add: a => a}, time: {on() {}}})
    const entries = [book(12, 'finished'), book(11, 'finished'), book(10, 'finished')].map((entry, i) => ({
        ...entry, title: '可以直接读到的需求名称', version: ['1.0','2.0','1.0'][i]
    }))
    shelf.display(entries, null, ['2.0', '1.0'], true)
    assert.deepEqual(shelf.badges.map(b => b.face.name), ['v2.0', 'v1.0', 'v1.0'])
    const [first, second, third] = shelf.slots
    assert.ok(second.book.position.z > first.book.position.z && first.book.position.z > third.book.position.z)
    for(const slot of [first, second, third]) {
        assert.ok(slot.book.scale.x > 4)
        assert.equal(slot.canvas.lines.join(''), slot.entry.title)
        assert.equal(slot.book.userData.chatHref, '/chat/#development/' + slot.entry.id)
    }
    const priorTextureVersion = third.map.version
    shelf.display(entries, null, ['2.0', '1.0'], true)
    assert.equal(third.map.version, priorTextureVersion)
})
