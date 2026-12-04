import { places } from './MapLayout.js'

const names = {
    brickBase:'砖块', hornBase:'喇叭', bowlingBallBase:'保龄球', bowlingPinBase:'球瓶',
    tile:'路砖', introStaticBase:'起点景观', playgroundStaticBase:'球场景观',
    introArrowKeyBase:'方向键', arrowKeyBase:'方向键', letter:'立体字', lemonBase:'柠檬',
    projectsDistinctionsFWABase:'FWA 奖杯', projectsDistinctionsAwwwardsBase:'Awwwards 奖杯',
    projectsDistinctionsCSSDABase:'CSSDA 奖杯'
}

export function sceneSnapshot(world) {
    return {objects:world.objects.items.length, bodies:world.physics.world.bodies.length,
        areas:world.areas.items.length, signs:world.roadSigns.signs.length}
}

export function registerScenery(world, key, section, start) {
    const registry = world.nativeScenery
    const label = places[key].label
    const objects = world.objects.items.slice(start.objects)
    const areas = world.areas.items.slice(start.areas)
    const counters = new Map()
    const add = (kind, name, data) => {
        const index = (counters.get(kind) || 0) + 1
        counters.set(kind, index)
        return registry.add(key + '-' + kind + '-' + index, name, data)
    }
    const free = new Set(objects)
    const standalone = (obj, extras = {}) => {
        const kind = obj.sceneryKind || 'object'
        free.delete(obj)
        const ordinal = (counters.get(kind) || 0) + 1
        const title = names[kind] || obj.sceneryLabel || '场景模型'
        add(kind, label + ' · ' + title + ' ' + ordinal,
            {roots:[], objects:[obj], ...extras})
    }
    for (const obj of objects) if (obj.sceneryKind === 'tile') standalone(obj)
    for (const {root, plate} of world.roadSigns.signs.slice(start.signs))
        add('sign', '路牌 · ' + plate.name, {roots:[root]})

    if (['chat','arcade','requirements','blog','information'].includes(key)) {
        const allBodies = world.physics.world.bodies.slice(start.bodies)
        const objectBodies = new Set(objects.map(obj => obj.collision.body))
        const points = [places[key]]
        if (section.reader) points.push(section.reader.view.center)
        add('building', label, {roots:[section.container], objects:[...free],
            bodies:allBodies.filter(body => !objectBodies.has(body)), areas, points, anchor:places[key]})
        return
    }
    if (key === 'projects') {
        for (const project of section.items) {
            for (const [i,board] of project.boards.items.entries()) {
                free.delete(board.structure)
                add('board', project.name + ' · 画板 ' + (i+1), {roots:[board.planeMesh], objects:[board.structure],
                    points:[board], anchor:board})
            }
            add('exhibit', project.name + ' · 展台', {roots:[project.floor.container], areas:[project.floor.area], points:[project]})
        }
    }
    if (key === 'playground') {
        for (const group of [section.brickWalls, section.bowling])
            add('reset', label + ' · 复位入口', {roots:[group.areaLabelMesh], areas:[group.resetArea]})
    }
    if (key === 'intro') {
        add('guide', '驾驶方向说明', {roots:[section.instructions.arrows.label.mesh]})
        if (section.otherInstructions) add('guide', '驾驶按键说明', {roots:[section.otherInstructions.container]})
    }
    if (key === 'wigs') add('entrance', label, {roots:[section.wigs.areaLabel], areas, points:[places[key]]})
    if (key === 'konami') add('guide', label + ' · 提示牌', {roots:[section.konamiCode.label]})
    for (const obj of free) standalone(obj)
}
