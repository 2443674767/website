import * as THREE from 'three'

// Respect glTF primitive indices. A shared accessor can contain vertices that
// belong to another mesh and must not affect this primitive's bounds or hull.
export function visitBuildMeshes(root, visit) {
    root.updateWorldMatrix(true, true)
    root.traverseVisible(mesh => {
        if (!mesh.isMesh || !mesh.geometry.attributes.position) return
        const {index, drawRange, attributes} = mesh.geometry
        const end = Math.min(index?.count ?? attributes.position.count, drawRange.start + drawRange.count)
        const indices = new Set()
        for (let i = drawRange.start; i < end; i++) indices.add(index ? index.getX(i) : i)
        const count = mesh.isInstancedMesh ? mesh.count : 1
        for (let i = 0; i < count; i++) {
            const matrix = mesh.matrixWorld.clone()
            if (mesh.isInstancedMesh) {
                const instance = new THREE.Matrix4()
                mesh.getMatrixAt(i, instance)
                matrix.multiply(instance)
            }
            visit(mesh, matrix, indices)
        }
    })
}
