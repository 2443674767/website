import * as THREE from 'three'

function verticalBounds(mesh)
{
    mesh.geometry.computeBoundingBox()
    const { min, max } = mesh.geometry.boundingBox
    return [mesh.position.z + min.z * mesh.scale.z, mesh.position.z + max.z * mesh.scale.z]
}

export default function fitProfileBoard(plane, structure, collision, image)
{
    plane.geometry.computeBoundingBox()
    const size = plane.geometry.boundingBox.getSize(new THREE.Vector3()).multiply(plane.scale)
    const aspect = image.naturalWidth / image.naturalHeight
    const height = Math.max(size.z * 1.35, size.x / aspect)
    const width = height * aspect
    // Keep unusual screenshots within the exhibit while retaining the native image ratio.
    const fit = Math.min(1, 8 / width, 18 / height)
    const across = width * fit / size.x
    const up = height * fit / size.z
    const horizontal = new THREE.Vector3(1, 0, 0).applyQuaternion(plane.quaternion)

    const base = structure.clone()
    const boxes = collision.clone()
    const frameParts = base.children.filter(part => part.isMesh && !/^floor/i.test(part.name))
    // Stretch from the bottom of the panel frame. Support feet and the bottoms of
    // the car's collision boxes stay at their original ground elevations.
    const sill = Math.min(verticalBounds(plane)[0], Math.max(...frameParts.map(part => verticalBounds(part)[0])))
    const mapHeight = z => z <= sill ? z : sill + (z - sill) * up
    for(const part of [plane, ...frameParts, ...boxes.children])
    {
        const [low, high] = verticalBounds(part)
        if(high > low) part.scale.z *= (mapHeight(high) - mapHeight(low)) / (high - low)
        part.position.z = mapHeight(low) - part.geometry.boundingBox.min.z * part.scale.z
        part.position.addScaledVector(horizontal, part.position.dot(horizontal) * (across - 1))
        part.scale.x *= across
    }
    return { base, collision: boxes }
}
