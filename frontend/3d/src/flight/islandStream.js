import { Box3, Vector3 } from 'three'
import { Octree } from 'three/addons/math/Octree.js'

const approachDistance = 16
const releaseDistance = 42
const parallelLoads = 2

export function disposeObjects(root) {
    const materials = new Set(), geometries = new Set(), textures = new Set()
    root.traverse(object => {
        if(object.geometry) geometries.add(object.geometry)
        if(object.material) for(const material of [].concat(object.material)) materials.add(material)
    })
    for(const material of materials) {
        for(const value of Object.values(material)) if(value?.isTexture) textures.add(value)
        material.dispose()
    }
    for(const geometry of geometries) geometry.dispose()
    for(const texture of textures) texture.dispose()
}

// Cache recently visited sectors as compressed bytes. Unloading a sector frees
// its octree and GPU buffers while a short return trip can reuse its GLB.
export function createChunkLoader(resolve, loader) {
    const recent = new Map()
    let bytes = 0
    return async (name, signal) => {
        let buffer = recent.get(name)
        if(buffer) recent.delete(name)
        else {
            const urls = await resolve([name])
            const response = await fetch(urls[name], {signal})
            if(!response.ok) throw new Error('岛屿模型暂不可用：' + response.status)
            buffer = await response.arrayBuffer()
            bytes += buffer.byteLength
        }
        recent.set(name, buffer)
        while(bytes > 1024 * 1024 && recent.size) {
            const oldest = recent.keys().next().value
            bytes -= recent.get(oldest).byteLength
            recent.delete(oldest)
        }
        try { return (await loader.parseAsync(buffer, '')).scene }
        catch(error) {
            if(recent.delete(name)) bytes -= buffer.byteLength
            throw error
        }
    }
}

export function createIslandStream(overview, load) {
    const sectors = overview.children.filter(node => node.isMesh).map(proxy => ({
        name:proxy.name, proxy, bounds:new Box3(new Vector3().fromArray(proxy.userData.min), new Vector3().fromArray(proxy.userData.max)),
        detail:null, tree:null, pending:null, controller:null, retryAt:0, failures:0, distance:Infinity
    }))
    const point = new Vector3()
    let active = 0, disposed = false

    function release(sector) {
        if(!sector.detail) return
        sector.detail.removeFromParent()
        disposeObjects(sector.detail)
        sector.tree.clear()
        sector.tree = sector.detail = null
        sector.proxy.visible = true
    }

    function start(sector) {
        active++
        const controller = new AbortController()
        sector.controller = controller
        sector.pending = (async () => {
            let detail
            try {
                detail = await load(sector.name, controller.signal)
                controller.signal.throwIfAborted()
                sector.tree = new Octree().fromGraphNode(detail)
                sector.detail = detail
                overview.add(detail)
                sector.proxy.visible = false
                sector.failures = sector.retryAt = 0
            } catch(error) {
                if(detail && !sector.detail) disposeObjects(detail)
                if(!controller.signal.aborted) {
                    sector.retryAt = performance.now() + Math.min(30000, 1000 * 2 ** Math.min(5, sector.failures++))
                }
                throw error
            } finally {
                active--
                sector.controller = sector.pending = null
            }
        })()
        return sector.pending
    }

    function locate(position) {
        for(const sector of sectors) {
            sector.distance = sector.bounds.distanceToPoint(position)
            if(sector.distance > releaseDistance) {
                sector.controller?.abort()
                release(sector)
            }
        }
        return sectors.filter(s => !s.detail && s.distance <= approachDistance)
            .sort((a,b) => a.distance - b.distance)
    }

    return {
        async prepare(position) {
            // Before takeoff the pilot's initial sector and its immediate neighbours
            // must already have collision meshes. The gate handles a failed request.
            const nearby = locate(position)
            for(let i=0; i<nearby.length; i+=parallelLoads) {
                await Promise.all(nearby.slice(i,i+parallelLoads).map(start))
            }
        },
        update(position) {
            if(disposed) return
            const now = performance.now()
            for(const sector of locate(position)) {
                if(active >= parallelLoads) break
                if(!sector.pending && sector.retryAt <= now) start(sector).catch(() => {})
            }
        },
        readyAt(position, radius) {
            return sectors.every(s => s.tree || s.bounds.distanceToPoint(position) > radius)
        },
        sphereIntersect(sphere) {
            let best = null
            for(const sector of sectors) {
                if(!sector.bounds.intersectsSphere(sphere)) continue
                let hit
                if(sector.tree) hit = sector.tree.sphereIntersect(sphere)
                else {
                    // Until the exact geometry arrives, treat its bounding box as solid.
                    sector.bounds.clampPoint(sphere.center, point)
                    const normal = sphere.center.clone().sub(point)
                    const distance = normal.length()
                    if(distance > 0) hit = {normal:normal.divideScalar(distance), depth:sphere.radius-distance}
                }
                if(hit && (!best || hit.depth > best.depth)) best = hit
            }
            return best
        },
        rayIntersect(ray, maxDistance) {
            let nearest = null
            for(const sector of sectors) {
                if(sector.bounds.distanceToPoint(ray.origin) > maxDistance || !ray.intersectsBox(sector.bounds)) continue
                let hit
                if(sector.tree) hit = sector.tree.rayIntersect(ray)
                else if(!sector.bounds.containsPoint(ray.origin) && ray.intersectBox(sector.bounds, point)) {
                    hit = {distance:ray.origin.distanceTo(point)}
                }
                if(hit && (!nearest || hit.distance < nearest.distance)) nearest = hit
            }
            return nearest
        },
        dispose() {
            disposed = true
            for(const sector of sectors) {
                sector.controller?.abort()
                release(sector)
            }
        }
    }
}
