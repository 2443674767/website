import * as THREE from 'three'

const v3 = point => new THREE.Vector3(point.x, point.y, point.z || 0)
const pose = (id, position) => ({id, position, rotation:[0,0,0], scale:[1,1,1]})
const validPosition = value => Array.isArray(value) && value.length === 3 && value.every(n => Number.isFinite(n) && Math.abs(n) <= 1e7)

// Original stage models often have separate render roots, Cannon bodies, and
// drive-in areas. Keep those relationships when changing their world position.
export class NativeScenery {
    constructor(physics) {
        this.physics = physics
        this.entries = new Map()
        this.overrides = new Map()
    }
    add(id, name, {roots, objects = [], bodies = [], areas = [], points = [], anchor}) {
        const visuals = [...roots, ...objects.map(object => object.container)]
        const origin = anchor ? v3(anchor) : visuals[0].getWorldPosition(new THREE.Vector3())
        const entry = {id, name, visuals, origin, position:origin.clone(), areas, points,
            bodies:[...bodies, ...objects.map(object => object.collision.body)],
            objects, origins:objects.map(object => object.collision.origin.position)}
        for (const visual of visuals) visual.userData.nativeId = id
        this.entries.set(id, entry)
        this.apply(entry, this.overrides.get(id))
        this.onAdd?.()
        return entry
    }
    load(transforms = []) {
        this.overrides = new Map(transforms.filter(t => validPosition(t?.position)).map(t => [t.id,t]))
        for (const entry of this.entries.values()) this.apply(entry, this.overrides.get(entry.id))
    }
    edit(id, position, persist) {
        if (!validPosition(position)) throw new Error('请输入有效的场景坐标')
        const entry = this.entries.get(id)
        if (position.every((n, i) => n === entry.position.getComponent(i))) return
        const after = pose(id, position)
        persist(this.overrides.get(id) || null, after)
        this.overrides.set(id, after)
        this.apply(entry, after)
    }
    apply(entry, transform) {
        const next = transform ? new THREE.Vector3(...transform.position) : entry.origin
        const delta = next.clone().sub(entry.position)
        if (!delta.lengthSq()) return
        const shift = point => {
            point.x += delta.x
            point.y += delta.y
            if ('z' in point) point.z += delta.z
        }
        for (const root of [...entry.visuals, ...entry.areas.map(area => area.container)]) {
            shift(root.position)
            root.updateMatrix()
            root.updateWorldMatrix(true, true)
        }
        for (const point of [...entry.origins, ...entry.points, ...entry.areas.map(area => area.position)]) shift(point)
        for (const body of entry.bodies) shift(body.position)
        for (const {collision,container} of entry.objects) {
            if (!collision.body.mass) continue
            const {body,origin} = collision
            body.position.copy(origin.position)
            body.quaternion.copy(origin.quaternion)
            body.velocity.setZero()
            body.angularVelocity.setZero()
            container.position.copy(body.position)
            container.quaternion.copy(body.quaternion)
        }
        for (const body of entry.bodies) {
            body.previousPosition.copy(body.position)
            body.interpolatedPosition.copy(body.position)
            body.aabbNeedsUpdate = true
            if (body.mass) body.wakeUp()
        }
        this.physics.broadphase.dirty = true
        entry.position.copy(next)
    }
    preview(entry, anchor = entry.position) {
        const group = new THREE.Group()
        for (const root of entry.visuals) {
            root.updateWorldMatrix(true, false)
            const clone = root.clone(true)
            root.matrixWorld.decompose(clone.position, clone.quaternion, clone.scale)
            clone.position.sub(anchor)
            clone.updateMatrix()
            group.add(clone)
        }
        return group
    }
}
