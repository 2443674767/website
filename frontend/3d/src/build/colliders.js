import * as THREE from 'three'
import CANNON from 'cannon'
import { visitBuildMeshes } from './vertices.js'
import { ConvexHull } from 'three/examples/jsm/math/ConvexHull.js'

// Some imported ramps are a single sheet. Give the underside thickness so the
// Cannon chassis and its wheel rays can both hit the original driving surface.
function thickenSheet(points) {
    const origin = points[0]
    const far = points.reduce((best, p) => p.distanceToSquared(origin) > best.distanceToSquared(origin) ? p : best)
    const span = origin.distanceTo(far)
    if (!span) return false
    const line = new THREE.Vector3().subVectors(far, origin).normalize()
    const cross = new THREE.Vector3(), normal = new THREE.Vector3()
    for (const point of points) {
        cross.subVectors(point, origin).cross(line)
        if (cross.lengthSq() > normal.lengthSq()) normal.copy(cross)
    }
    if (normal.length() < span * 1e-8) return false
    normal.normalize()
    if (points.some(p => Math.abs(cross.subVectors(p, origin).dot(normal)) > span * 1e-7)) return true
    if (normal.z > 0) normal.negate()
    const thickness = Math.min(span * 0.01, 0.03)
    const count = points.length
    for (let i = 0; i < count; i++) points.push(points[i].clone().addScaledVector(normal, thickness))
    return true
}

// Bound Cannon's separating-axis cost. Retain the six axis extrema and
// support points over a Fibonacci sphere for highly tessellated mesh parts.
const directions = [[1,0,0],[-1,0,0],[0,1,0],[0,-1,0],[0,0,1],[0,0,-1]].map(v => new THREE.Vector3(...v))
for (let i = 0; i < 56; i++) {
    const z = 1 - 2 * (i + 0.5) / 56
    const radius = Math.sqrt(1 - z * z)
    const angle = i * Math.PI * (3 - Math.sqrt(5))
    directions.push(new THREE.Vector3(radius * Math.cos(angle), radius * Math.sin(angle), z))
}

function meshHull(mesh, matrix, indices) {
    let points = Array.from(indices, i => mesh.getVertexPosition(i, new THREE.Vector3()).applyMatrix4(matrix))
    if (points.length > 64) {
        const support = directions.map(direction => {
            let best = points[0], maximum = -Infinity
            for (const p of points) {
                const projection = p.dot(direction)
                if (projection > maximum) { best = p; maximum = projection }
            }
            return best
        })
        points = Array.from(new Set(support))
    }
    if (points.length < 3 || !thickenSheet(points)) return null
    const hull = new ConvexHull().setFromPoints(points)
    const pointIndices = new Map(), vertices = []
    const faces = hull.faces.map(face => {
        const polygon = []
        let edge = face.edge
        do {
            const point = edge.head().point
            if (!pointIndices.has(point)) {
                pointIndices.set(point, vertices.length)
                vertices.push(point)
            }
            polygon.push(pointIndices.get(point))
            edge = edge.next
        } while (edge !== face.edge)
        return polygon
    })
    if (!faces.length) return null
    const center = vertices.reduce((sum, v) => sum.add(v), new THREE.Vector3()).divideScalar(vertices.length)
    return { vertices, faces, center }
}

export function getCollisionHulls(visual) {
    const hulls = []
    visitBuildMeshes(visual, (mesh, matrix, indices) => {
        const hull = meshHull(mesh, matrix, indices)
        if (hull) hulls.push(hull)
    })
    if (!hulls.length) throw new Error('模型没有可碰撞的表面')
    return hulls
}

export function buildBody(hulls, item, material) {
    const scale = new THREE.Vector3(...item.scale)
    const bounds = new THREE.Box3()
    for (const hull of hulls) for (const p of hull.vertices) bounds.expandByPoint(p)
    const center = bounds.getCenter(new THREE.Vector3()).multiply(scale)
    const body = new CANNON.Body({ mass:item.fixed ? 0 : 10, material })
    for (const hull of hulls) {
        const vertices = hull.vertices.map(v => new CANNON.Vec3(
            (v.x - hull.center.x) * scale.x, (v.y - hull.center.y) * scale.y, (v.z - hull.center.z) * scale.z
        ))
        const shape = new CANNON.ConvexPolyhedron(vertices, hull.faces)
        const offset = hull.center.clone().multiply(scale).sub(center)
        body.addShape(shape, new CANNON.Vec3(offset.x, offset.y, offset.z))
    }
    return { body, center }
}
