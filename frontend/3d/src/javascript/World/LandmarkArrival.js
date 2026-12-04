import { places } from './MapLayout.js'

export function requestedLandmark(url)
{
    const id = url.searchParams.get('landmark')
    return url.searchParams.get('map') === 'default' && Object.hasOwn(places, id) ? id : null
}

// Areas have 2D proximity coordinates, but their actual floor markers and the
// Konami guide also carry elevation and orientation in the scene hierarchy.
export function landmarkPose(world, id)
{
    const { sections, easterEggs } = world
    let anchor, approachY = 0, heading = Math.PI / 2
    switch (id)
    {
        case 'requirements': anchor = sections.requirements.area.container; break
        case 'arcade':
        case 'chat':
        case 'blog':
            anchor = world.nativeScenery.entries.get(id + '-building-1').areas[0].container
            break
        case 'mountain': anchor = world.nativeScenery.entries.get('mountain-sign').areas[0].container; break
        case 'playground':
            anchor = sections.playground.bowling.resetArea.container
            heading = Math.PI
            break
        case 'information': anchor = sections.information.links.items[0].area.container; break
        case 'projects': anchor = sections.projects.items.at(-1).floor.area.container; break
        case 'wigs': anchor = easterEggs.wigs.area.container; break
        case 'konami':
            anchor = easterEggs.konamiCode.label
            approachY = -2.5
            break
    }
    if (!anchor) {
        const {x, y} = places[id]
        return [x, y, .8, 0, 0, -Math.SQRT1_2, Math.SQRT1_2]
    }

    const position = anchor.localToWorld(anchor.position.clone().set(0, approachY, 0))
    const forward = anchor.position.clone().set(Math.cos(heading), Math.sin(heading), 0).transformDirection(anchor.matrixWorld)
    const yaw = Math.atan2(forward.y, forward.x)
    return [position.x, position.y, position.z + .8, 0, 0, Math.sin(yaw / 2), Math.cos(yaw / 2)]
}

export async function prepareLandmarkArrival(world, id)
{
    await world.stream.whenReady(id)
    const pose = landmarkPose(world, id)
    await world.stream.clearForCar(pose[0], pose[1])
    return pose
}
