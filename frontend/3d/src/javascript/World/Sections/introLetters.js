import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import outlines from './introLettering.json' with { type: 'json' }

export const introLetterYaw = 0.66
export const introLetterRows = [
    { text: 'ZHANG YUAN', across: -5.85, back: -3.0, height: 0.46, color: 0x4a5869, foot: 0xb6c6d9, mass: 0.36 },
    { text: '张源·World', across: 2.05, back: -2.1, height: 0.78, color: 0x2e435d, foot: 0xb6c6d9, mass: 0.60 },
    { text: 'HELLO WORLD', across: 2.15, back: 5.4, height: 0.51, color: 0x3d6894, foot: 0xb6c6d9, mass: 0.36 }
]

const light = new THREE.Vector3(-0.35, -0.72, 0.7).normalize()
const material = new THREE.MeshBasicMaterial({ vertexColors: true })

function trace(path, points, center, height)
{
    path.moveTo((points[0] - center) * height, points[1] * height)
    for(let i = 2; i < points.length; i += 2)
    {
        path.lineTo((points[i] - center) * height, points[i + 1] * height)
    }
    path.closePath()
    return path
}

function colorGeometry(geometry, color)
{
    const faces = geometry.index ? geometry.toNonIndexed() : geometry
    const normals = faces.getAttribute('normal')
    const normal = new THREE.Vector3()
    const tint = new THREE.Color()
    const rgb = new Float32Array(normals.count * 3)
    for(let i = 0; i < normals.count; i++)
    {
        normal.fromBufferAttribute(normals, i)
        tint.setHex(color).multiplyScalar(0.48 + 0.52 * Math.max(0, normal.dot(light)))
        tint.toArray(rgb, i * 3)
    }
    faces.deleteAttribute('normal')
    faces.deleteAttribute('uv')
    faces.setAttribute('color', new THREE.BufferAttribute(rgb, 3))
    return faces
}

export function createIntroLetters(row)
{
    const letters = outlines[row.text].map(([character, center, contours]) =>
    {
        const { height } = row
        const footHeight = Math.max(0.075, height * 0.085)
        const footDepth = Math.max(0.26, height * 0.32)
        const depth = footDepth * 0.63
        const bevel = Math.min(0.023, depth * 0.13)
        const shapes = contours.map(([edge, ...holes]) =>
        {
            const shape = trace(new THREE.Shape(), edge, center, height)
            shape.holes = holes.map(hole => trace(new THREE.Path(), hole, center, height))
            return shape
        })
        const centerZ = (height + footHeight) / 2
        const letter = new THREE.ExtrudeGeometry(shapes, {
            depth, bevelEnabled: true, bevelSize: bevel, bevelThickness: bevel, bevelSegments: 2
        }).rotateX(Math.PI / 2).translate(0, depth / 2, footHeight - centerZ)
        letter.computeBoundingBox()
        const glyphSize = letter.boundingBox.getSize(new THREE.Vector3())
        const glyphCenter = letter.boundingBox.getCenter(new THREE.Vector3())
        const footWidth = glyphSize.x + Math.min(0.10, height * 0.15)
        const foot = new THREE.BoxGeometry(footWidth, footDepth, footHeight)
            .translate(0, 0, footHeight / 2 - centerZ)

        const mesh = new THREE.Mesh(mergeGeometries([
            colorGeometry(foot, row.foot),
            colorGeometry(letter, row.color)
        ]), material)
        mesh.name = 'sceneArt_IntroLetter_' + character
        const base = new THREE.Group()
        base.add(mesh)

        const collision = new THREE.Group()
        const footBox = new THREE.Object3D()
        footBox.name = 'cube'
        footBox.position.z = footHeight / 2 - centerZ
        footBox.scale.set(footWidth, footDepth, footHeight)
        const glyphBox = new THREE.Object3D()
        glyphBox.name = 'cube'
        glyphBox.position.copy(glyphCenter)
        glyphBox.scale.copy(glyphSize)
        collision.add(footBox, glyphBox)

        return { base, collision, centerZ, across: center * height, footWidth, footDepth }
    })

    // Preserve the font's word spacing while keeping each physical foot separate.
    let accumulatedGap = 0
    let rightEdge = -Infinity
    for(const letter of letters)
    {
        letter.across += accumulatedGap
        const extra = Math.max(0, rightEdge + 0.035 - (letter.across - letter.footWidth / 2))
        letter.across += extra
        accumulatedGap += extra
        rightEdge = letter.across + letter.footWidth / 2
    }
    const leftEdge = letters[0].across - letters[0].footWidth / 2
    for(const letter of letters)
    {
        letter.across += row.across - (leftEdge + rightEdge) / 2
    }
    return letters
}
