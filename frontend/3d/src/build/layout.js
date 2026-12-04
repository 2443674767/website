import * as THREE from 'three'
import { equal } from './map-cloud.js'
import { buildBody, getCollisionHulls } from './colliders.js'
import { disposeBuildVisual, loadBuildVisual } from './model.js'

const storagePrefix = 'personal-hub-build-instance-v1:'
const triplet = value => Array.isArray(value) && value.length === 3 && value.every(Number.isFinite)
function valid(item) {
    return typeof item?.id === 'string' && typeof item.modelId === 'string' && typeof item.fixed === 'boolean' &&
        [item.position, item.rotation, item.scale].every(triplet) && item.scale.every(n => n > 0)
}
export async function fetchModel(id, signal, mapId) {
    const response = await fetch(`/api/world/build-models/${encodeURIComponent(id)}${mapId ? `?map_id=${encodeURIComponent(mapId)}` : ''}`, {cache:'no-store', signal})
    if (!response.ok) throw new Error('模型已移除或暂时无法访问')
    return response.json()
}

export class BuildLayout {
    constructor({ scene, physics, storage, materials, loadVisual = loadBuildVisual, fetchModel: lookup = fetchModel }) {
        Object.assign(this, {scene, physics, materials, loadVisual, fetchModel:lookup})
        this.providedStorage = storage
        this.items = new Map()
        this.objects = new Map()
        this.errors = new Map()
        this.assets = new Map()
        this.offset = new THREE.Vector3()
    }
    get storage() { return this.providedStorage ?? window.localStorage }
    save(item) {
        if (this.persist) return this.persist(this.items.get(item.id) || null, item)
        this.storage.setItem(storagePrefix + item.id, JSON.stringify(item))
    }
    async restore() {
        const storage = this.storage
        for (let i = 0; i < storage.length; i++) {
            const key = storage.key(i)
            if (!key?.startsWith(storagePrefix)) continue
            let item
            try { item = JSON.parse(storage.getItem(key)) } catch { continue }
            if (valid(item) && storagePrefix + item.id === key) this.items.set(item.id, item)
        }
        await this.retry()
    }
    async loadItems(items) {
        const next = new Map(items.filter(valid).map(item => [item.id, item]))
        for (const [id, item] of this.items) {
            if (!equal(item, next.get(id))) {
                this.detach(id)
                this.errors.delete(id)
            }
        }
        this.items = next
        await this.retry()
    }
    retry() {
        if (!this.recovery) this.recovery = this.restoreMissing().finally(() => { this.recovery = null })
        return this.recovery
    }
    async restoreMissing() {
        const groups = new Map()
        for (const item of this.items.values()) {
            if (this.objects.has(item.id)) continue
            if (!groups.has(item.modelId)) groups.set(item.modelId, [])
            groups.get(item.modelId).push(item)
        }
        const queue = groups.entries()
        const worker = async () => {
            for (const [modelId, items] of queue) {
                try {
                    const model = await this.fetchModel(modelId)
                    for (const [index,item] of items.entries()) {
                        if (index && index % 8 === 0) await new Promise(resolve => setTimeout(resolve, 0))
                        if (!this.items.has(item.id)) continue
                        const asset = await this.acquire(model)
                        if (!this.items.has(item.id)) this.release(asset)
                        else this.mount(item, asset)
                    }
                } catch (error) {
                    for (const item of items) {
                        if (this.items.has(item.id) && !this.objects.has(item.id)) this.errors.set(item.id, error.message)
                    }
                }
            }
        }
        await Promise.all([worker(), worker()])
    }
    retain(model) {
        let asset = this.assets.get(model.id)
        if (!asset) {
            asset = {id:model.id, refs:0, controller:new AbortController()}
            this.assets.set(model.id, asset)
            const {signal} = asset.controller
            asset.ready = this.loadVisual(model, signal).then(async visual => {
                if (signal.aborted) {
                    disposeBuildVisual(visual)
                    signal.throwIfAborted()
                }
                asset.visual = visual
                asset.hulls = await getCollisionHulls(visual, signal)
            })
        }
        asset.refs++
        return asset
    }
    async acquire(model) {
        const asset = this.retain(model)
        try { await asset.ready; return asset }
        catch (error) { this.release(asset); throw error }
    }
    release(asset) {
        if (--asset.refs === 0) {
            asset.controller.abort()
            this.assets.delete(asset.id)
            if (asset.visual) disposeBuildVisual(asset.visual)
        }
    }
    mount(item, asset) {
        try {
            const visual = asset.visual.clone(true)
            const hulls = asset.hulls
            const collider = buildBody(hulls, item, this.materials?.[item.fixed ? 'floor' : 'dummy'])
            const entry = { visual, hulls, asset, ...collider }
            visual.userData.buildId = item.id
            this.applyPose(entry, item)
            this.physics.addBody(entry.body)
            this.scene.add(visual)
            this.objects.set(item.id, entry)
            this.errors.delete(item.id)
        } catch (error) {
            this.release(asset)
            throw error
        }
    }
    applyPose({ visual, body, center }, item) {
        visual.scale.fromArray(item.scale)
        visual.rotation.set(...item.rotation.map(THREE.MathUtils.degToRad))
        visual.position.fromArray(item.position)
        body.quaternion.copy(visual.quaternion)
        this.offset.copy(center).applyQuaternion(visual.quaternion).add(visual.position)
        body.position.copy(this.offset)
        body.velocity.setZero(); body.angularVelocity.setZero()
        body.aabbNeedsUpdate = true
        body.wakeUp()
        this.physics.broadphase.dirty = true
        visual.updateMatrixWorld(true)
    }
    async add(model, position, signal) {
        const current = await this.fetchModel(model.id, signal)
        signal?.throwIfAborted()
        const item = { id:crypto.randomUUID(), modelId:current.id, name:current.name, position, rotation:[0,0,0], scale:[1,1,1], fixed:true }
        if (!valid(item)) throw new Error('模型位置无效')
        const asset = await this.acquire(current)
        if (signal?.aborted) {
            this.release(asset)
            signal.throwIfAborted()
        }
        this.mount(item, asset)
        try { this.save(item) } catch (error) { this.detach(item.id); throw error }
        this.items.set(item.id, item)
        return item
    }
    edit(id, patch) {
        const item = {...this.items.get(id), ...patch}
        if (!valid(item)) throw new Error('请输入有效坐标，缩放需要大于零')
        const entry = this.objects.get(id)
        if (!entry) throw new Error('模型尚未载入')
        const previous = this.items.get(id)
        const rebuild = previous.fixed !== item.fixed || item.scale.some((n,i) => n !== previous.scale[i])
        const collider = rebuild ? buildBody(entry.hulls, item, this.materials?.[item.fixed ? 'floor':'dummy']) : null
        this.save(item)
        this.items.set(id, item)
        if (rebuild) {
            this.physics.removeBody(entry.body)
            Object.assign(entry, collider)
            this.physics.addBody(entry.body)
        }
        this.applyPose(entry, item)
    }
    detach(id) {
        const entry = this.objects.get(id)
        if (entry) {
            this.physics.removeBody(entry.body)
            entry.visual.removeFromParent()
            this.release(entry.asset)
            this.objects.delete(id)
        }
    }
    remove(id) {
        const previous = this.items.get(id)
        if (!previous) return
        if (this.persist) this.persist(previous, null)
        else this.storage.removeItem(storagePrefix + id)
        this.items.delete(id)
        this.detach(id)
        this.errors.delete(id)
    }
    tick() {
        for (const {body, visual, center} of this.objects.values()) {
            if (!body.mass) continue
            visual.quaternion.copy(body.quaternion)
            visual.position.copy(body.position).sub(this.offset.copy(center).applyQuaternion(visual.quaternion))
        }
    }
}
