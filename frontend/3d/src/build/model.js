import * as THREE from 'three'
import { visitBuildMeshes } from './vertices.js'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'

function generatedVisual({ kind, width, length, height }) {
    if (![width, length, height].every(value => Number.isFinite(value) && value > 0)) throw new Error('模型尺寸无效')
    let geometry
    let color = '#84a9bc'
    if (kind === 'ramp') {
        const x = width / 2, y = length / 2
        geometry = new THREE.BufferGeometry()
        geometry.setAttribute('position', new THREE.Float32BufferAttribute([
            -x,-y,0, x,-y,0, x,y,0, -x,y,0, -x,y,height, x,y,height
        ], 3))
        geometry.setIndex([0,2,1, 0,3,2, 0,1,5, 0,5,4, 1,2,5, 0,4,3, 2,3,4, 2,4,5])
        color = '#498caa'
    } else if (kind === 'box') {
        geometry = new THREE.BoxGeometry(width, length, height)
        geometry.translate(0, 0, height / 2)
        color = '#d29b6e'
    } else if (kind === 'cylinder') {
        geometry = new THREE.CylinderGeometry(0.5, 0.5, 1, 24)
        geometry.rotateX(Math.PI / 2).scale(width, length, height).translate(0, 0, height / 2)
    } else {
        throw new Error('无法识别模型类型')
    }
    geometry.computeVertexNormals()
    const group = new THREE.Group()
    group.add(new THREE.Mesh(geometry, new THREE.MeshStandardMaterial({ color, flatShading:true, roughness:0.82 })))
    return group
}

export async function prepareUploadedVisual(scene, signal) {
    const group = new THREE.Group()
    const axis = new THREE.Group()
    axis.rotation.x = Math.PI / 2
    axis.add(scene)
    group.add(axis)
    const bounds = new THREE.Box3()
    await visitBuildMeshes(group, vertices => vertices(point => bounds.expandByPoint(point)), signal)
    if (bounds.isEmpty() || ![...bounds.min, ...bounds.max].every(Number.isFinite)) throw new Error('模型没有可显示的几何体')
    const center = bounds.getCenter(new THREE.Vector3())
    axis.position.set(-center.x, -center.y, -bounds.min.z)
    return group
}

export async function loadBuildVisual(model, signal, mapId) {
    signal?.throwIfAborted()
    if (model.kind !== 'glb') return generatedVisual(model)
    const response = await fetch(`/api/world/build-models/${encodeURIComponent(model.id)}/file${mapId ? `?map_id=${encodeURIComponent(mapId)}` : ''}`, { credentials:'same-origin', signal })
    if (!response.ok) throw new Error('模型文件无法读取，请检查访问权限')
    const manager = new THREE.LoadingManager()
    manager.setURLModifier(url => {
        if (/^(blob:|data:)/i.test(url)) return url
        throw new Error('GLB 文件需要内嵌贴图与几何数据')
    })
    const buffer = await response.arrayBuffer()
    signal?.throwIfAborted()
    const gltf = await new GLTFLoader(manager).parseAsync(buffer, '')
    try {
        signal?.throwIfAborted()
        return await prepareUploadedVisual(gltf.scene, signal)
    } catch (error) {
        disposeBuildVisual(...gltf.scenes)
        throw error
    }
}

export function disposeBuildVisual(...visuals) {
    const resources = new Set()
    for (const visual of visuals) visual.traverse(part => {
        if (part.geometry) resources.add(part.geometry)
        for (const material of [].concat(part.material || [])) {
            resources.add(material)
            for (const value of Object.values(material)) if (value?.isTexture) resources.add(value)
        }
    })
    for (const resource of resources) {
        resource.source?.data?.close?.()
        resource.dispose()
    }
}
