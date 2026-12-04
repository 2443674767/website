import assert from 'node:assert/strict'
import test from 'node:test'
import { CloudLayout, legacyItems, legacyPrefix, mergeLayout, selectMap } from '../src/build/map-cloud.js'

const mine = 'a'.repeat(32)
const guest = 'b'.repeat(32)
const item = {id:'item-1', modelId:'ramp', name:'练车坡', position:[1,2,3], rotation:[0,0,0], scale:[1,1,1], fixed:true}
function storage() {
    const values = new Map()
    return {get length() { return values.size }, key:i => [...values.keys()][i], getItem:k => values.get(k) ?? null,
        setItem:(k,v) => values.set(k,v), removeItem:k => values.delete(k)}
}

test('selection respects build, requirement, explicit destinations, saved visits and account ownership', () => {
    const url = path => new URL(path, 'https://example.test')
    const dir = {mine:{id:mine},visit:{mapId:guest}}
    assert.equal(selectMap(url('/'),dir),guest)
    assert.equal(selectMap(url('/?map=default'),dir),'default')
    assert.equal(selectMap(url('/?map=' + guest + '#build'),dir),mine)
    assert.equal(selectMap(url('/#requirements'),dir),'default')
    assert.equal(selectMap(url('/#build'),{}),'default')
    assert.equal(selectMap(url('/#build'),{account:{id:'one'}}),'mine')
    assert.equal(selectMap(url('/?map=default#build'),{...dir,admin:true}),'default')
    assert.equal(selectMap(url('/'),{}),'default')
})

test('old browser items survive a failed migration, merge with the cloud and only clear after acknowledgement', async () => {
    const local = storage()
    const other = {...item, id:'item-2'}
    local.setItem(legacyPrefix + item.id, JSON.stringify(item))
    let map = {owned:true,revision:7,items:[other]}
    let online = false
    const cloud = new CloudLayout(mine,local,()=>{},async (path,method,body) => {
        if (!method) return map
        if (!online) throw new Error('offline')
        assert.equal(body.revision,7)
        map = {owned:true,...body,revision:8}
    })
    assert.deepEqual(cloud.overlay(map.items),[other])
    cloud.importLegacy()
    assert.deepEqual(cloud.overlay(map.items),[other,item])
    await cloud.flush()
    assert.equal(local.length,1)
    online = true
    await cloud.flush()
    assert.deepEqual(map.items,[other,item])
    assert.equal(local.length,0)
    local.setItem(legacyPrefix + item.id, JSON.stringify(item))
    cloud.importLegacy()
    await cloud.flush()
    assert.equal(map.revision,8)
    assert.equal(local.length,0)
})

test('revision conflicts merge independent edits and never overwrite a conflicting server value silently', async () => {
    const local = storage()
    let server = {owned:true,revision:2,items:[item]}
    let conflicts
    let calls = 0
    const cloud = new CloudLayout(mine,local,(_, keys) => { conflicts = keys },async (path,method,body) => {
        if (!method) return structuredClone(server)
        if (++calls === 1) {
            server.items[0] = {...item, fixed:false}
            server.revision++
            throw Object.assign(new Error(),{status:409})
        }
        assert.equal(body.revision,server.revision)
        server = {owned:true,items:body.items, revision:server.revision+1}
    })
    const moved = {...item,position:[3,4,5]}
    cloud.record(item,moved)
    await cloud.flush()
    assert.deepEqual(server.items,[{...moved,fixed:false}])
    cloud.record(moved,{...moved,position:[6,7,8]})
    server.items[0].position = [10,11,12]
    await cloud.flush()
    assert.equal(conflicts.length,1)
    assert.equal(local.length,1)
    assert.deepEqual(server.items[0].position,[10,11,12])
    await cloud.resolve(conflicts,true)
    assert.deepEqual(server.items[0].position,[6,7,8])
    assert.equal(server.items[0].fixed,false)
    assert.equal(local.length,0)
})

test('drafts stay scoped to the owner map and deleting a local draft can be replayed after reload', () => {
    const local = storage()
    const owner = new CloudLayout(mine,local,()=>{},async () => {throw new Error('offline')})
    owner.record(null,item)
    assert.deepEqual(new CloudLayout(guest,local).overlay([]),[])
    assert.deepEqual(new CloudLayout(mine,local).overlay([]),[item])
    owner.record(item,null)
    assert.deepEqual(owner.overlay([]),[])
    assert.deepEqual(mergeLayout([item],[{key:'delete',value:{before:item,after:null}}],[]).items,[])
})

test('a different cloud placement with the same legacy id is preserved until the owner chooses a version', async () => {
    const local = storage()
    local.setItem(legacyPrefix + item.id, JSON.stringify(item))
    let conflicts
    const map = {owned:true,revision:4,items:[{...item,position:[4,5,6]}]}
    const cloud = new CloudLayout(mine,local,(_,keys) => { conflicts = keys },async (path,method,body) => {
        if (!method) return map
        map.items = body.items
        map.revision++
    })
    cloud.importLegacy()
    await cloud.flush()
    assert.equal(map.revision,4)
    assert.equal(local.length,1)
    assert.deepEqual(conflicts,[cloud.prefix + '0:legacy:' + item.id])
    await cloud.resolve(conflicts,true)
    assert.deepEqual(map.items,[item])
    assert.equal(local.length,0)
})

test('default scenery and warehouse changes share a revision and stale snapshots cannot replay', async () => {
    const local = storage()
    let server = {owned:true,generation:1,revision:4,items:[],nativeTransforms:[]}
    const req = async (path,method,data) => {
        if (method) server = {...server,...data,revision:server.revision+1}
        return server
    }
    const scene = {id:'road',position:[1,2,0],rotation:[0,0,0],scale:[1,1,1]}
    const cloud = new CloudLayout('default',local,()=>{},req,1)
    cloud.recordNative(null,scene)
    cloud.record(null,item)
    assert.equal(await cloud.flush(),true)
    assert.equal(server.revision,5)
    assert.deepEqual(server.nativeTransforms,[scene])
    assert.deepEqual(server.items,[item])
    cloud.recordNative(scene,{...scene,position:[4,0,0]})
    server = {...server,generation:2,items:[],nativeTransforms:[]}
    assert.equal(await cloud.flush(),false)
    assert.deepEqual(new CloudLayout('default',local,()=>{},req,2).overlayNative([]),[])
    assert.equal(server.revision,5)
})
