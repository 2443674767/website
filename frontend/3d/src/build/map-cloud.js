import { restoreAccount } from './account.js'
const mapsURL = '/api/world/maps'
export const legacyPrefix = 'personal-hub-build-instance-v1:'

let draftStorage
export function getDraftStorage() {
    if (draftStorage) return draftStorage
    try {
        const storage = window.localStorage
        const key = 'personal-hub-storage-check:' + crypto.randomUUID()
        storage.setItem(key, '')
        storage.removeItem(key)
        draftStorage = storage
    } catch {
        const values = new Map()
        draftStorage = {
            get length() { return values.size },
            key: index => [...values.keys()][index],
            getItem: key => values.get(key) ?? null,
            setItem: (key, value) => values.set(key, value),
            removeItem: key => values.delete(key)
        }
    }
    return draftStorage
}

export async function requestMap(path = '', method = 'GET', data) {
    const response = await fetch(mapsURL + path, {
        method, cache:'no-store', credentials:'same-origin',
        headers:data ? {'Content-Type':'application/json'} : undefined,
        body:data ? JSON.stringify(data) : undefined
    })
    if (!response.ok) {
        const error = new Error('地图服务暂时无法访问，请重试。')
        error.status = response.status
        throw error
    }
    return response.json()
}

export function readDirectory() {
    return restoreAccount().then(() => requestMap())
}

export function selectMap(url, directory) {
    const explicit = url.searchParams.get('map')
    if (url.hash === '#requirements') return 'default'
    if (url.hash === '#build') {
        if (explicit === 'default' && directory.admin) return 'default'
        const owned = directory.ownedMaps || (directory.mine ? [directory.mine] : [])
        if (owned.some(map => map.id === explicit)) return explicit
        return directory.mine?.id || (directory.account ? 'mine' : 'default')
    }
    return explicit || directory.visit?.mapId || 'default'
}

function records(storage, prefix) {
    const result = []
    for (let i = 0; i < storage.length; i++) {
        const key = storage.key(i)
        if (!key?.startsWith(prefix)) continue
        const raw = storage.getItem(key)
        try { result.push({key, raw, value:JSON.parse(raw)}) } catch { /* Ignore unrelated malformed records. */ }
    }
    return result.sort((a, b) => a.key.localeCompare(b.key))
}

export function legacyItems(storage) {
    return records(storage, legacyPrefix).filter(({key, value}) =>
        key === legacyPrefix + value?.id && typeof value.modelId === 'string' &&
        typeof value.fixed === 'boolean' && [value.position, value.rotation, value.scale].every(v =>
            Array.isArray(v) && v.length === 3 && v.every(Number.isFinite)) && value.scale.every(n => n > 0))
}

export function equal(first, second) {
    if (first === second) return true
    if (!first || !second || typeof first !== 'object' || typeof second !== 'object') return false
    const keys = Object.keys(first)
    return keys.length === Object.keys(second).length && keys.every(key => equal(first[key], second[key]))
}

// Replay only locally edited fields over the current cloud revision. An overlapping edit
// keeps both the server value and the local journal until the owner resolves it.
export function mergeLayout(items, edits, legacy) {
    const merged = new Map(items.map(item => [item.id, item]))
    const conflicts = []
    for (const {key, value:item} of legacy) {
        const current = merged.get(item.id)
        if (current && !equal(current, item)) conflicts.push(key)
        merged.set(item.id, item)
    }
    for (const {key, value:{before, after, override}} of edits) {
        const id = (after || before).id
        const current = merged.get(id) || null
        if (equal(current, after)) continue
        if (!before || !after || !current) {
            if (!override && !equal(current, before)) conflicts.push(key)
            if (after) merged.set(id, after)
            else merged.delete(id)
            continue
        }
        const updated = {...current}
        for (const field of Object.keys(after)) {
            if (equal(before[field], after[field])) continue
            if (!override && !equal(current[field], before[field]) && !equal(current[field], after[field])) conflicts.push(key)
            updated[field] = after[field]
        }
        merged.set(id, updated)
    }
    return {items:[...merged.values()], conflicts:[...new Set(conflicts)]}
}

export class CloudLayout {
    constructor(id, storage, notify, request = requestMap, generation = null) {
        Object.assign(this, {id, storage, notify, request, generation})
        this.prefix = 'personal-hub-map-edit-v1:' + id + ':'
        if (generation !== null) this.prefix += generation + ':'
        this.order = 0
    }
    overlay(items) {
        return mergeLayout(items, this.edits(false), []).items
    }
    edits(native) {
        return records(this.storage, this.prefix).filter(entry => Boolean(entry.value.native) === native)
    }
    overlayNative(items) {
        return mergeLayout(items, this.edits(true), []).items
    }
    recordNative(before, after) {
        this.record(before, after, true)
    }
    importLegacy() {
        for (const {key, value} of legacyItems(this.storage)) {
            this.storage.setItem(this.prefix + '0:legacy:' + value.id, JSON.stringify({before:null, after:value}))
            this.storage.removeItem(key)
        }
    }
    record(before, after, native = false) {
        const key = this.prefix + Date.now() + ':' + String(this.order++).padStart(8, '0') + ':' + crypto.randomUUID()
        this.storage.setItem(key, JSON.stringify({before, after, native}))
        this.notify('布局待同步。')
        clearTimeout(this.timer)
        this.timer = setTimeout(() => this.flush(), 180)
    }
    resolve(keys, useLocal) {
        for (const key of keys) {
            const raw = this.storage.getItem(key)
            if (!raw) continue
            if (key.startsWith(this.prefix)) {
                if (useLocal) this.storage.setItem(key, JSON.stringify({...JSON.parse(raw), override:true}))
                else this.storage.removeItem(key)
            }
        }
        return this.flush()
    }
    flush() {
        if (this.saving) return this.saving
        const save = () => this.save().catch(error => {
            this.notify(error.status === 403 ? '部分模型无法保存，编辑已保留，可移除无权使用的模型后重试。' : '布局保留在本机，稍后会再次同步。')
            return false
        })
        this.saving = (globalThis.navigator?.locks ? navigator.locks.request(this.prefix, save) : save())
            .finally(() => { this.saving = null })
        return this.saving
    }
    async save() {
        for (let attempt = 0; attempt < 4; attempt++) {
            const edits = this.edits(false)
            const nativeEdits = this.edits(true)
            if (!edits.length && !nativeEdits.length) return true
            const map = await this.request('/' + this.id)
            if (!map.owned) throw new Error('地图归属已变更')
            if (this.generation !== null && map.generation !== this.generation) {
                this.notify('站长已替换默认地图，请刷新后编辑新布局。')
                return false
            }
            const merged = mergeLayout(map.items, edits, [])
            const native = mergeLayout(map.nativeTransforms || [], nativeEdits, [])
            const conflicts = [...merged.conflicts, ...native.conflicts]
            if (conflicts.length) {
                this.notify('同一实例也在其他页面被修改。请选择要保留的版本。', conflicts)
                return false
            }
            if (!equal(map.items, merged.items) || !equal(map.nativeTransforms || [], native.items)) {
                try {
                    await this.request('/' + this.id + '/layout', 'PUT', {revision:map.revision, items:merged.items, ...(this.generation !== null && {nativeTransforms:native.items})})
                } catch (error) {
                    if (error.status === 409) continue
                    throw error
                }
            }
            for (const {key, raw} of [...edits, ...nativeEdits]) {
                if (this.storage.getItem(key) === raw) this.storage.removeItem(key)
            }
            this.notify('布局已同步至云端。')
        }
        if (records(this.storage, this.prefix).length) {
            this.notify('布局保留在本机，稍后继续同步。')
            return false
        }
        return true
    }
}
