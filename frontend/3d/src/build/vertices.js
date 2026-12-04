import * as THREE from 'three'

// An accessor can contain unused positions. Walk its rendered range and track
// references in a bitset so repeated indices only transform one vertex.
export async function visitBuildMeshes(root, visit, signal) {
    signal?.throwIfAborted()
    root.updateWorldMatrix(true, true)
    const meshes = []
    root.traverseVisible(mesh => {
        if (mesh.isMesh && mesh.geometry.attributes.position) meshes.push(mesh)
    })
    const vertex = new THREE.Vector3()
    let deadline = performance.now() + 8
    let processed = 0
    for (const mesh of meshes) {
        const {index, drawRange, attributes} = mesh.geometry
        const end = Math.min(index?.count ?? attributes.position.count, drawRange.start + drawRange.count)
        const count = mesh.isInstancedMesh ? mesh.count : 1
        for (let i = 0; i < count; i++) {
            const matrix = mesh.matrixWorld.clone()
            if (mesh.isInstancedMesh) {
                const instance = new THREE.Matrix4()
                mesh.getMatrixAt(i, instance)
                matrix.multiply(instance)
            }
            await visit(async consume => {
                const seen = index && new Uint8Array(Math.ceil(attributes.position.count / 8))
                for (let start = drawRange.start; start < end; start += 4096) {
                    signal?.throwIfAborted()
                    const stop = Math.min(start + 4096, end)
                    for (let j = start; j < stop; j++) {
                        const id = index ? index.getX(j) : j
                        if (seen) {
                            const mask = 1 << (id & 7)
                            if (seen[id >>> 3] & mask) continue
                            seen[id >>> 3] |= mask
                        }
                        consume(mesh.getVertexPosition(id, vertex).applyMatrix4(matrix))
                    }
                    processed += stop - start
                    if (processed >= 65536 || performance.now() >= deadline) {
                        if (globalThis.scheduler?.yield) await globalThis.scheduler.yield()
                        else await new Promise(resolve => setTimeout(resolve, 0))
                        deadline = performance.now() + 8
                        processed = 0
                    }
                }
            })
            signal?.throwIfAborted()
        }
    }
}
