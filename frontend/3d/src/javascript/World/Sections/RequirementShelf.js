import * as THREE from 'three'
import CANNON from 'cannon'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { groupRequirements, requirementChatURL, requirementPage, requirementRefreshMs } from '../../blogClient.js'

import { createRequirementLedger } from './RequirementLedger.js'

// The shelf also renders in the driving scene (layer 0). Close-up reading uses only this layer.
const readingLayer = 1
const shelfYaw = .62
const shelfScale = .72
const shelfTiers = ['待处理', '开发中', '已实现']
const versionOrder = new Intl.Collator('en', {numeric: true})
const covers = {
    pending: { field: '#c6c4f5', ink: '#242c54', edge: '#838bc4' },
    queued: { field: '#b3dcef', ink: '#143a52', edge: '#6698b8' },
    started: { field: '#166dd4', ink: '#ffffff', edge: '#0c4d9e' },
    finished: { field: '#aedccd', ink: '#16463f', edge: '#5c9c90' }
}
const systemFont = '-apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif'

function drawCover(canvas, entry, showVersion)
{
    const ctx = canvas.getContext('2d')
    const { width, height } = canvas
    const palette = covers[entry.state] || covers.pending
    ctx.fillStyle = palette.field
    ctx.fillRect(0, 0, width, height)
    ctx.fillStyle = palette.edge
    ctx.fillRect(0, 0, 5, height)
    ctx.fillStyle = palette.ink
    ctx.textAlign = 'left'
    ctx.textBaseline = 'middle'
    const pad = 15
    const maxWidth = width - 2 * pad
    const chars = Array.from(entry.title.trim().replace(/\s+/gu, ' '))
    const caption = showVersion && entry.version ? 'v' + entry.version : ''
    const top = caption ? 37 : 8
    if(caption)
    {
        ctx.font = '650 25px ' + systemFont
        ctx.fillText(caption, pad, 21, maxWidth)
    }
    // Fit short titles on a single line. Wrap before reducing type, down to a readable minimum.
    let lines
    let lineHeight
    const sizes = width < 400 ? [60, 53, 46, 37, 29] : [67, 60, 53, 46]
    for(const size of sizes)
    {
        ctx.font = '700 ' + size + 'px ' + systemFont
        lineHeight = size * 1.12
        lines = ['']
        for(const char of chars)
        {
            if(lines.at(-1) && ctx.measureText(lines.at(-1) + char).width > maxWidth) lines.push('')
            lines[lines.length - 1] += char
        }
        const capacity = Math.max(1, Math.floor((height - top - 6) / lineHeight))
        if(lines.length <= capacity) break
        if(size === sizes.at(-1))
        {
            lines.length = capacity
            const last = Array.from(lines.at(-1))
            while(last.length && ctx.measureText(last.join('') + '…').width > maxWidth) last.pop()
            lines[capacity - 1] = last.join('') + '…'
        }
    }
    if(lines.length === 2 && !lines[1].endsWith('…'))
    {
        // Balance two-line names without breaking a Latin word or a model number.
        const left = Array.from(lines[0])
        while(left.length > 1)
        {
            const right = left.at(-1) + lines[1]
            if(ctx.measureText(right).width > ctx.measureText(left.slice(0, -1).join('')).width) break
            left.pop()
            lines[1] = right
        }
        while(left.length && /[a-z0-9]$/i.test(left.at(-1)) && /^[a-z0-9]/i.test(lines[1])
            && ctx.measureText(left.at(-1) + lines[1]).width <= maxWidth) lines[1] = left.pop() + lines[1]
        lines[0] = left.join('').trimEnd()
        lines[1] = lines[1].trimStart()
    }
    const middle = (height + top - 6) / 2
    lines.forEach((line, i) => ctx.fillText(line, pad, middle + (i - (lines.length - 1) / 2) * lineHeight))
}

function sign(label, width, height, color = '#17273c')
{
    const canvas = document.createElement('canvas')
    canvas.width = 768
    canvas.height = Math.ceil(canvas.width * height / width)
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = color
    ctx.font = '650 ' + Math.round(canvas.height * .88) + 'px ' + systemFont
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(label, canvas.width / 2, canvas.height * .53, canvas.width * .95)
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    const face = new THREE.Mesh(new THREE.PlaneGeometry(width, height),
        new THREE.MeshBasicMaterial({map, transparent: true, depthWrite: false}))
    face.rotation.x = Math.PI / 2
    face.name = label
    return face
}

function roundedOutline(path, width, height, radius, centerZ)
{
    const l = -width / 2, r = width / 2
    const b = centerZ - height / 2, t = centerZ + height / 2
    path.moveTo(l + radius, b)
    path.lineTo(r - radius, b)
    path.quadraticCurveTo(r, b, r, b + radius)
    path.lineTo(r, t - radius)
    path.quadraticCurveTo(r, t, r - radius, t)
    path.lineTo(l + radius, t)
    path.quadraticCurveTo(l, t, l, t - radius)
    path.lineTo(l, b + radius)
    path.quadraticCurveTo(l, b, l + radius, b)
    return path
}

function cabinet()
{
    const parts = []
    const light = new THREE.Vector3(-.34, -.70, .85).normalize()
    const normal = new THREE.Vector3()
    const tint = new THREE.Color()
    const finish = (geometry, color) =>
    {
        const normals = geometry.attributes.normal
        const colors = new Float32Array(normals.count * 3)
        for(let i = 0; i < normals.count; i++)
        {
            normal.fromBufferAttribute(normals, i)
            const diffuse = Math.max(0, normal.dot(light))
            tint.setHex(color).multiplyScalar(.70 + .25 * diffuse + .15 * diffuse ** 8).toArray(colors, i * 3)
        }
        geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3))
        parts.push(geometry)
    }
    const slab = (x, y, z, w, d, h, radius, color) =>
        finish(new RoundedBoxGeometry(w, d, h, 2, radius).translate(x, y, z), color)

    // The enclosure is one rounded, hollow aluminium body. The shelves bridge the open recess.
    const outline = roundedOutline(new THREE.Shape(), 8.33, 5.13, .53, 2.95)
    outline.holes.push(roundedOutline(new THREE.Path(), 7.94, 3.98, .29, 2.47))
    const frame = new THREE.ExtrudeGeometry(outline, {
        depth: .55, bevelEnabled: true, bevelThickness: .045, bevelSize: .045, bevelSegments: 3, curveSegments: 14
    }).rotateX(Math.PI / 2).translate(0, .20, 0)
    finish(frame, 0xe4ebf1)
    slab(0, .29, 2.48, 8.00, .18, 4.08, .08, 0xc3d2e2)
    for(const x of [-2.86, 2.86])
    {
        slab(x, .02, .25, .36, .55, .46, .12, 0x8497a8)
        slab(x, -.08, .09, 1.42, .91, .18, .08, 0xb9c6d2)
    }
    for(const z of [.64, 1.94, 3.24])
    {
        slab(0, .18, z - .055, 7.48, .23, .12, .055, 0x8a9db1)
        slab(0, -.13, z, 7.68, .92, .105, .048, 0xf0f5fa)
    }

    const mesh = new THREE.Mesh(mergeGeometries(parts), new THREE.MeshBasicMaterial({vertexColors: true}))
    parts.forEach(geometry => geometry.dispose())
    const heading = sign('需求书架', 3.42, .70)
    heading.position.set(-1.68, -.41, 4.96)
    mesh.add(heading)

    const buttonShape = roundedOutline(new THREE.Shape(), 2.18, .74, .37, 0)
    const buttonGeometry = new THREE.ExtrudeGeometry(buttonShape, {
        depth: .10, bevelEnabled: true, bevelSize: .025, bevelThickness: .025, bevelSegments: 2, curveSegments: 12
    }).rotateX(Math.PI / 2)
    const button = new THREE.Mesh(buttonGeometry, new THREE.MeshBasicMaterial({color: 0x0069d4}))
    button.position.set(2.57, -.40, 4.96)
    const submit = sign('提需求', 1.62, .46, '#ffffff')
    submit.position.y = -.135
    submit.userData.chatHref = button.userData.chatHref = requirementChatURL()
    button.add(submit)
    mesh.add(button)
    return mesh
}

function arrangeTiers(items, directory, reading)
{
    const rows = shelfTiers.map(label => ({label, indices: []}))
    if(reading && items.length <= rows.length)
    {
        let row = 0
        for(const group of groupRequirements(items, directory))
        {
            for(const item of group.items) rows[row++] = {label: group.label, indices: [items.indexOf(item)]}
        }
        return rows
    }
    if(!items.length || items.some(item => item.state !== 'finished' || !item.version))
    {
        items.forEach((item, i) =>
        {
            const row = item.state === 'finished' ? 2 : item.state === 'started' ? 1 : 0
            rows[row].indices.push(i)
        })
        return rows
    }
    const present = new Set(items.map(item => item.version))
    const releases = [...new Set([...directory.filter(v => present.has(v)), ...[...present].sort((a, b) => versionOrder.compare(b, a))])]
    if(releases.length === 1)
    {
        // Keep the original ID order from top left to bottom right, balancing this release across the display.
        let next = 0
        const usedRows = Math.min(rows.length, items.length)
        for(let row = 0; row < usedRows; row++)
        {
            rows[row].label = 'v' + releases[0]
            const count = Math.ceil((items.length - next) / (usedRows - row))
            for(let col = 0; col < count; col++) rows[row].indices.push(next++)
        }
        return rows
    }
    releases.slice(0, 3).forEach((release, row) => { rows[row].label = 'v' + release })
    if(releases.length > 3) rows[2].label = '更早版本'
    items.forEach((item, i) => rows[Math.min(releases.indexOf(item.version), 2)].indices.push(i))
    return rows
}

function tierBadge(container, z)
{
    const canvas = document.createElement('canvas')
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    const face = new THREE.Mesh(new THREE.PlaneGeometry(1, 1), new THREE.MeshBasicMaterial({map, transparent: true, depthWrite: false}))
    const back = new THREE.Mesh(new RoundedBoxGeometry(1, .20, 1, 2, .09), new THREE.MeshBasicMaterial({color: 0xd9e4ee}))
    face.rotation.x = Math.PI / 2
    face.position.set(0, -.521, z)
    back.position.set(0, -.416, z)
    face.visible = back.visible = false
    container.add(back, face)
    return {face, back, canvas, map}
}

function updateTierBadge(badge, label, width)
{
    const {face, back, canvas, map} = badge
    face.visible = back.visible = Boolean(label)
    if(!label || face.name === label && face.scale.x === width) return
    face.name = label
    const height = label.length > 16 ? .84 : .54
    face.scale.set(width, height, 1)
    back.scale.set(width, 1, height)
    face.position.x = back.position.x = -3.84 + width / 2
    map.dispose()
    canvas.width = Math.ceil(width * 288)
    canvas.height = Math.ceil(height * 288)
    const ctx = canvas.getContext('2d')
    const maxWidth = canvas.width * .91
    let lines
    let size = Math.round(.32 * 288)
    for(; size >= 10; size -= 2)
    {
        ctx.font = '650 ' + size + 'px ' + systemFont
        lines = ['']
        for(const char of label)
        {
            if(lines.at(-1) && ctx.measureText(lines.at(-1) + char).width > maxWidth) lines.push('')
            lines[lines.length - 1] += char
        }
        if(lines.length * size * 1.1 <= canvas.height * .92) break
    }
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = '#21354c'
    lines.forEach((line, i) => ctx.fillText(line, canvas.width / 2, canvas.height / 2 + (i - (lines.length - 1) / 2) * size * 1.1, maxWidth))
    map.needsUpdate = true
}

export default class RequirementShelf
{
    constructor({ x, y, camera, physics, areas, time })
    {
        this.camera = camera
        this.container = new THREE.Group()
        this.container.name = 'requirement-bookshelf'
        this.container.userData.blogArea = 'requirements'
        this.container.position.set(x, y, 0)
        this.container.rotation.z = shelfYaw
        this.container.scale.setScalar(shelfScale)
        this.container.add(cabinet())
        this.badges = [3.84, 2.54, 1.24].map(z => tierBadge(this.container, z))
        const collider = new CANNON.Body({ mass: 0 })
        collider.addShape(new CANNON.Box(new CANNON.Vec3(4.2 * shelfScale, .54 * shelfScale, 2.77 * shelfScale)))
        collider.position.set(x, y, 2.77 * shelfScale)
        collider.quaternion.setFromAxisAngle(new CANNON.Vec3(0, 0, 1), shelfYaw)
        physics.world.addBody(collider)
        const approach = this.container.localToWorld(new THREE.Vector3(-.35, -3.15, 0))
        this.area = areas.add({ position: new THREE.Vector2(approach.x, approach.y), halfExtents: new THREE.Vector2(1.32, .85) })
        this.slots = []
        const binding = new THREE.MeshBasicMaterial({ color: 0x8194ab })
        const sheets = new THREE.MeshBasicMaterial({ color: 0xf4f6fb })
        const block = new RoundedBoxGeometry(1.02, .23, 1.08, 2, .038)
        for(let i = 0; i < 6; i++)
        {
            const canvas = document.createElement('canvas')
            canvas.height = 176
            const map = new THREE.CanvasTexture(canvas)
            map.colorSpace = THREE.SRGBColorSpace
            const cover = new THREE.MeshBasicMaterial({ map })
            const book = new THREE.Mesh(block, [sheets, binding, binding, cover, sheets, binding])
            book.visible = false
            this.container.add(book)
            this.slots.push({ book, canvas, map })
        }
        this.container.traverse(object => object.layers.enable(readingLayer))
        this.view = { center: new THREE.Vector3(), normal: new THREE.Vector3(.015, -1, .09).normalize().applyQuaternion(this.container.quaternion), distance: 0 }
        time.on('tick', () =>
        {
            if(Math.hypot(camera.target.x - this.container.position.x, camera.target.y - this.container.position.y) < 26) this.preview(time.elapsed)
        })
        this.latest = []
        this.latestVersions = []
        this.nextRefresh = 0
    }

    display(items, selectedID = null, versions = [], reading = false)
    {
        const rows = arrangeTiers(items, versions, reading)
        rows.forEach(({label, indices}, row) =>
        {
            const count = indices.length
            const available = 7.68 - count * 1.02 - Math.max(0, count - 1) * .08 - .19
            const width = Math.min(available, 3.15, Math.max(1.02, .19 * label.length + .30))
            updateTierBadge(this.badges[row], count ? label : '', width)
            if(!count) return
            const gap = .10
            const coverWidth = (7.68 - width - .19 - (count - 1) * gap) / count
            const start = -3.84 + width + .19 + coverWidth / 2
            const showVersion = label === '更早版本' || label === '已实现'
            indices.forEach((index, col) =>
            {
                const entry = items[index]
                const slot = this.slots[index]
                slot.book.visible = true
                slot.book.userData.chatHref = requirementChatURL(entry.id)
                slot.book.scale.x = coverWidth / 1.02
                slot.book.position.set(start + col * (coverWidth + gap), selectedID === entry.id ? -.61 : -.42, 3.835 - row * 1.30)
                const pixels = Math.round(coverWidth * 160)
                if(slot.canvas.width === pixels && slot.showVersion === showVersion && slot.entry?.id === entry.id && slot.entry.title === entry.title && slot.entry.state === entry.state && slot.entry.version === entry.version) return
                slot.entry = entry
                if(slot.canvas.width !== pixels)
                {
                    slot.map.dispose()
                    slot.canvas.width = pixels
                }
                slot.showVersion = showVersion
                drawCover(slot.canvas, entry, showVersion)
                slot.map.needsUpdate = true
            })
        })
        for(const slot of this.slots.slice(items.length))
        {
            slot.book.visible = false
            slot.book.userData.chatHref = undefined
        }
    }

    async preview(elapsed)
    {
        if(this.panel || this.previewBusy || elapsed < this.nextRefresh || document.hidden) return
        this.previewBusy = true
        this.nextRefresh = elapsed + requirementRefreshMs
        const generation = this.generation
        try
        {
            const { items, versions = [] } = await requirementPage()
            if(this.generation !== generation) return
            this.latest = items
            this.latestVersions = versions
            this.display(items, null, versions)
        }
        catch { this.nextRefresh = elapsed + requirementRefreshMs }
        finally { this.previewBusy = false }
    }

    frame(stage)
    {
        const canvas = this.camera.renderer.domElement.getBoundingClientRect()
        const box = stage.getBoundingClientRect()
        if(!box.width || !box.height) return
        const camera = this.camera.instance
        // Shift the optical centre into the free part of the screen so the shelf stays front-facing.
        const offsetX = canvas.left + canvas.width / 2 - box.left - box.width / 2
        const offsetY = canvas.top + canvas.height / 2 - box.top - box.height / 2
        camera.setViewOffset(canvas.width, canvas.height, offsetX, offsetY, canvas.width, canvas.height)
        this.container.localToWorld(this.view.center.set(0, -.32, 2.77))
        const scale = shelfScale * Math.max(8.62 / box.width, 5.80 / box.height)
        const focalLength = canvas.height / (2 * Math.tan(THREE.MathUtils.degToRad(camera.fov / 2)))
        this.view.distance = focalLength * scale + .53 * shelfScale
        this.camera.bookshopView = this.view
    }

    open(content, preferred)
    {
        this.generation = (this.generation || 0) + 1
        this.drivingLayers = this.camera.instance.layers.mask
        this.camera.instance.layers.set(readingLayer)
        this.area.container.visible = false
        const stage = document.createElement('div')
        stage.className = 'requirement-stage'
        stage.addEventListener('click', event =>
        {
            const bounds = this.camera.renderer.domElement.getBoundingClientRect()
            const pointer = new THREE.Vector2((event.clientX - bounds.left) * 2 / bounds.width - 1, 1 - (event.clientY - bounds.top) * 2 / bounds.height)
            const ray = new THREE.Raycaster()
            ray.setFromCamera(pointer, this.camera.instance)
            const hit = ray.intersectObject(this.container, true).find(({object}) => object.visible)
            if(hit?.object.userData.chatHref) location.assign(hit.object.userData.chatHref)
        })
        content.append(stage)
        this.display(this.latest.slice(0, 3), null, this.latestVersions, true)
        this.panel = createRequirementLedger(content, preferred, catalog =>
        {
            const {items, versions = []} = catalog.page
            this.display(items, null, versions, true)
        })
        this.observer = new ResizeObserver(() => this.frame(stage))
        this.observer.observe(stage)
        this.frame(stage)
    }

    close()
    {
        if(!this.panel) return
        this.panel.close()
        this.camera.instance.clearViewOffset()
        this.camera.instance.layers.mask = this.drivingLayers
        this.area.container.visible = true
        this.observer.disconnect()
        this.panel = null
        if(this.camera.bookshopView === this.view) this.camera.bookshopView = null
        this.display(this.latest, null, this.latestVersions)
        this.nextRefresh = 0
    }
}
