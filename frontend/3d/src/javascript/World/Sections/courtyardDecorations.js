import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'

const colors = {
    cinnabar: 0xb52c24,
    lacquer: 0x732b23,
    gold: 0xe1ad54,
    tile: 0x294b4a,
    ridge: 0x456968,
    stone: 0xb9a890,
    stoneTrim: 0x92816d,
    bamboo: 0x688448,
    leaf: 0x3e694c
}

const light = new THREE.Vector3(0.45, -0.6, 0.8).normalize()

function addLantern({ box, oval, post }, x, y, z, face)
{
    box(x, y - face * 0.26, z + 0.62, 0.14, 0.67, 0.12, colors.lacquer)
    post(x, y, z + 0.46, 0.045, 0.25, colors.gold)
    oval(x, y, z, 0.43, 0.43, 0.40, colors.cinnabar, 16)
    for(const dz of [-0.34, 0.34])
    {
        post(x, y, z + dz, 0.22, 0.085, colors.gold)
    }
    post(x, y, z - 0.52, 0.043, 0.3, colors.gold)
    post(x, y, z - 0.72, 0.075, 0.17, colors.cinnabar, 8)
    for(let i = 0; i < 8; i++)
    {
        const angle = i * Math.PI / 4
        oval(x + 0.426 * Math.cos(angle), y + 0.426 * Math.sin(angle), z,
            0.028, 0.028, 0.27, 0xd15237, 6)
    }
}

function addLion({ box, oval, solid }, x, y, face, ball)
{
    box(x, y, 0.15, 1.12, 1.44, 0.3, colors.stoneTrim, true)
    box(x, y, 0.34, 0.95, 1.24, 0.12, colors.stone)
    oval(x, y - face * 0.12, 0.79, 0.35, 0.45, 0.44, colors.stone)
    oval(x, y + face * 0.15, 1.13, 0.43, 0.32, 0.40, colors.stoneTrim)
    oval(x, y + face * 0.28, 1.28, 0.33, 0.29, 0.31, colors.stone)
    for(const side of [-1, 1])
    {
        const cheek = x + side * 0.15
        const foot = x + side * 0.25
        oval(foot, y + face * 0.25, 0.63, 0.105, 0.15, 0.27, colors.stone)
        oval(foot, y + face * 0.41, 0.46, 0.15, 0.19, 0.09, colors.stone)
        oval(x + side * 0.29, y + face * 0.21, 1.48, 0.105, 0.09, 0.12, colors.stone)
        oval(cheek, y + face * 0.527, 1.35, 0.057, 0.039, 0.048, 0x483e32)
        oval(cheek, y + face * 0.56, 1.23, 0.13, 0.105, 0.092, colors.stone)
        for(const height of [0.99, 1.13, 1.28, 1.48])
        {
            oval(x + side * (height === 1.48 ? 0.15 : 0.32), y + face * 0.35, height,
                0.12, 0.105, 0.108, colors.stone)
        }
    }
    oval(x, y + face * 0.635, 1.27, 0.10, 0.045, 0.054, colors.stoneTrim)
    if(ball)
    {
        oval(x + 0.24, y + face * 0.50, 0.55, 0.16, 0.16, 0.16, colors.stoneTrim)
    }
    solid(x, y, 0.59, 1.12, 1.44, 1.18)
}

function addPavilion({ box, post, tube, paint, solid }, x, y)
{
    box(x, y, 0.13, 4.35, 3.95, 0.26, colors.stone, true)
    box(x, y - 2.08, 0.08, 1.65, 0.42, 0.16, colors.stoneTrim, true)
    for(const dx of [-1.55, 1.55])
    {
        for(const dy of [-1.35, 1.35])
        {
            post(x + dx, y + dy, 0.37, 0.25, 0.27, colors.stoneTrim, 8)
            post(x + dx, y + dy, 1.58, 0.16, 2.55, colors.cinnabar)
            box(x + dx, y + dy, 2.78, 0.62, 0.53, 0.19, colors.lacquer)
            box(x + dx, y + dy, 2.93, 0.86, 0.71, 0.14, colors.cinnabar)
            solid(x + dx, y + dy, 1.45, 0.39, 0.39, 2.4)
        }
    }
    for(const dy of [-1.35, 1.35])
    {
        box(x, y + dy, 2.85, 3.58, 0.28, 0.23, colors.lacquer)
    }
    for(const dx of [-1.55, 1.55])
    {
        box(x + dx, y, 2.85, 0.28, 3.15, 0.23, colors.lacquer)
    }

    // Four sloped faces share the corner ridges, with the tips rising at the eaves.
    for(let face = 0; face < 4; face++)
    {
        const angle = face * Math.PI / 2
        const roofPoint = (s, t) =>
        {
            const edge = 0.10 + 2.25 * t
            const u = s * edge
            return new THREE.Vector3(
                x + u * Math.cos(angle) - edge * Math.sin(angle),
                y + u * Math.sin(angle) + edge * Math.cos(angle),
                3.03 + 1.58 * (1 - t) ** 2 + 0.47 * t ** 3 * Math.abs(s) ** 3
            )
        }
        for(let strip = 0; strip < 14; strip++)
        {
            const left = -1 + strip / 7
            const right = left + 1 / 7
            const vertices = []
            for(let row = 0; row < 5; row++)
            {
                const a = roofPoint(left, row / 5)
                const b = roofPoint(right, row / 5)
                const c = roofPoint(left, (row + 1) / 5)
                const d = roofPoint(right, (row + 1) / 5)
                for(const point of [a, b, c, b, d, c]) vertices.push(...point)
            }
            const geometry = new THREE.BufferGeometry()
            geometry.setAttribute('position', new THREE.Float32BufferAttribute(vertices, 3))
            geometry.computeVertexNormals()
            paint(geometry, strip % 2 === 0 ? colors.tile : colors.ridge)
        }
        tube(Array.from({ length: 8 }, (_, i) => roofPoint(-1, i / 7)), 0.072, colors.ridge)
        tube(Array.from({ length: 9 }, (_, i) => roofPoint(i / 4 - 1, 1)), 0.056, colors.gold)
    }
    post(x, y, 4.72, 0.16, 0.26, colors.ridge, 8)
    post(x, y, 4.89, 0.075, 0.12, colors.gold, 8)
}

function addScreen({ box, tube, solid }, x, y)
{
    box(x, y, 0.13, 3.76, 0.96, 0.26, colors.stoneTrim, true)
    box(x, y, 1.12, 3.4, 0.48, 1.87, colors.lacquer)
    box(x, y, 2.14, 3.87, 0.78, 0.20, colors.tile)
    box(x, y, 2.29, 3.58, 0.55, 0.11, colors.ridge)
    solid(x, y, 1.15, 3.76, 0.76, 2.3)

    // Place the same relief on both faces so it can be seen from either gate.
    for(const side of [-1, 1])
    {
        const front = y + side * 0.27
        box(x, y + side * 0.245, 1.15, 3.08, 0.04, 1.46, colors.cinnabar)
        for(const dx of [-0.86, 0.86])
        {
            tube([
                [-0.62, -0.13], [-0.32, -0.13], [-0.45, 0.10], [-0.25, 0.32],
                [0.01, 0.19], [0.16, 0.28], [0.36, 0.14], [0.31, -0.05],
                [0.57, -0.05], [0.43, -0.19], [-0.02, -0.19], [-0.14, -0.04], [0.02, 0.04]
            ].map(([u, v]) => new THREE.Vector3(x + dx + side * u, front, 1.25 + v)), 0.035, colors.gold)
        }
        // A continuous angular meander borders the cloud relief.
        for(let i = 0; i < 6; i++)
        {
            const left = x - 1.39 + i * 0.45
            for(const [dx, z, width, height] of [
                [0.22, 0.57, 0.45, 0.035], [0, 0.66, 0.035, 0.21], [0.14, 0.75, 0.30, 0.035],
                [0.27, 0.70, 0.035, 0.13], [0.16, 0.65, 0.22, 0.035]
            ])
            {
                box(left + dx, front, z, width, 0.035, height, colors.gold)
            }
        }
    }
}

function addBamboo({ box, post, tube, paint }, x, y)
{
    box(x, y, 0.23, 1.15, 0.84, 0.46, colors.stoneTrim, true)
    box(x, y, 0.46, 1.2, 0.9, 0.08, colors.stone)
    for(const [dx, dy, height, lean] of [[-0.33, 0, 1.98, -0.3], [-0.13, 0.21, 2.74, -0.18],
        [0.13, -0.14, 2.36, 0.22], [0.35, 0.13, 2.07, 0.31]])
    {
        const foot = new THREE.Vector3(x + dx, y + dy, 0.49)
        const tip = new THREE.Vector3(x + dx + lean, y + dy, height)
        tube([foot, tip], 0.053, colors.bamboo)
        for(const t of [0.25, 0.46, 0.65, 0.82])
        {
            const joint = foot.clone().lerp(tip, t)
            post(joint.x, joint.y, joint.z, 0.065, 0.040, colors.leaf, 8)
            const side = t < 0.6 ? -1 : 1
            for(const direction of [-1, 1])
            {
                const end = joint.clone().add(new THREE.Vector3(side * 0.46, direction * 0.27, 0.16))
                const geometry = new THREE.BufferGeometry().setFromPoints([
                    joint, joint.clone().lerp(end, 0.46).add(new THREE.Vector3(0, -0.10, 0.10)), end,
                    joint, end, joint.clone().lerp(end, 0.52).add(new THREE.Vector3(0, 0.14, 0.02))
                ])
                geometry.computeVertexNormals()
                paint(geometry, colors.leaf)
            }
        }
    }
}

export default function createCourtyardDecorations(gates)
{
    const base = new THREE.Group()
    const collision = new THREE.Group()
    const pieces = []
    const normal = new THREE.Vector3()
    const tint = new THREE.Color()

    const paint = (geometry, color) =>
    {
        const faces = geometry.index ? geometry.toNonIndexed() : geometry
        const normals = faces.getAttribute('normal')
        const rgb = new Float32Array(normals.count * 3)
        for(let i = 0; i < normals.count; i++)
        {
            normal.fromBufferAttribute(normals, i)
            tint.setHex(color).multiplyScalar(0.64 + 0.36 * Math.max(0, normal.dot(light)))
            tint.toArray(rgb, i * 3)
        }
        faces.deleteAttribute('normal')
        faces.deleteAttribute('uv')
        faces.setAttribute('color', new THREE.BufferAttribute(rgb, 3))
        pieces.push(faces)
    }

    const build = {
        paint,
        solid(x, y, z, width, depth, height)
        {
            const box = new THREE.Object3D()
            box.name = 'cube'
            box.position.set(x, y, z)
            box.scale.set(width, depth, height)
            collision.add(box)
        },
        box(x, y, z, width, depth, height, color, collidable = false)
        {
            paint(new THREE.BoxGeometry(width, depth, height).translate(x, y, z), color)
            if(collidable) build.solid(x, y, z, width, depth, height)
        },
        oval(x, y, z, rx, ry, rz, color, segments = 10)
        {
            paint(new THREE.SphereGeometry(1, segments, 7).scale(rx, ry, rz).translate(x, y, z), color)
        },
        post(x, y, z, radius, height, color, segments = 12)
        {
            paint(new THREE.CylinderGeometry(radius, radius, height, segments)
                .rotateX(Math.PI / 2).translate(x, y, z), color)
        },
        tube(points, radius, color)
        {
            const path = new THREE.CatmullRomCurve3(points)
            paint(new THREE.TubeGeometry(path, points.length * 3, radius, 6), color)
        }
    }

    for(const gate of gates)
    {
        const outward = gate.name === 'north' ? 1 : -1
        for(const side of [-1, 1])
        {
            addLion(build, gate.x + side * 4.25, gate.y + outward * 2.3, outward, side === outward)
            for(const face of [-1, 1])
            {
                addLantern(build, gate.x + side * 3.26, gate.y + face * (gate.depth / 2 + 0.58), 3.27, face)
            }
        }
    }

    const northY = gates.find(gate => gate.name === 'north')?.y ?? 9.9
    const gardenY = northY - 4.25
    addPavilion(build, 15.8, gardenY)
    addScreen(build, 22.7, gardenY)
    addBamboo(build, 19.8, gardenY + 0.1)
    addBamboo(build, 25.25, gardenY - 0.2)

    // Keep decorative geometry in one draw call and leave the authored GLB intact.
    const mesh = new THREE.Mesh(mergeGeometries(pieces), new THREE.MeshBasicMaterial({
        vertexColors: true, side: THREE.DoubleSide
    }))
    mesh.name = 'contactArt_CourtyardDecorations'
    base.add(mesh)
    return { base, collision }
}
