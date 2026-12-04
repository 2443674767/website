import { finish, labelFont, panel } from '../sceneInterface.js'
import * as THREE from 'three'
import CANNON from 'cannon'
import { mapChatURL } from '../MapNickname.js'

const yaw = .52

function mesh(parent, geometry, material, x, y, z)
{
    const part = new THREE.Mesh(geometry, material)
    part.position.set(x, y, z)
    parent.add(part)
    return part
}

function labelMaterial()
{
    const canvas = document.createElement('canvas')
    canvas.width = 512
    canvas.height = 128
    const context = canvas.getContext('2d')
    panel(context, 0, 0, 512, 128, 32, finish.silver)
    panel(context, 4, 4, 504, 120, 29, finish.white)
    context.fillStyle = finish.ink
    context.font = labelFont(75)
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    context.fillText('聊天室', 256, 66)
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    return new THREE.MeshBasicMaterial({ map, transparent: true })
}

function createOnlineStatus(time, camera, position)
{
    const canvas = document.createElement('canvas')
    canvas.width = 384
    canvas.height = 96
    const context = canvas.getContext('2d')
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    const badge = new THREE.Sprite(new THREE.SpriteMaterial({ map, toneMapped: false }))
    badge.name = '聊天室在线人数'
    badge.scale.set(2.48, .62, 1)
    badge.position.z = .94

    const draw = (label, color) =>
    {
        if(badge.userData.label === label) return
        badge.userData.label = label
        panel(context, 0, 0, canvas.width, canvas.height, 48, finish.silver)
        panel(context, 3, 3, canvas.width - 6, canvas.height - 6, 45, finish.ink)
        context.textAlign = 'left'
        context.textBaseline = 'middle'
        context.fillStyle = color
        context.font = labelFont(28)
        context.fillText('●', 25, 49)
        context.textAlign = 'center'
        context.fillStyle = finish.white
        context.font = labelFont(43)
        context.fillText(label, 210, 49, 308)
        map.needsUpdate = true
    }

    draw('读取中', finish.silver)
    let nextRefresh = 0
    let inFlight = false
    time.on('tick', async () =>
    {
        if(inFlight || time.elapsed < nextRefresh || document.hidden ||
            Math.hypot(camera.target.x - position.x, camera.target.y - position.y) > 22) return
        nextRefresh = time.elapsed + 10000
        inFlight = true
        try
        {
            const response = await fetch('/chat/api/online', { signal: AbortSignal.timeout(5000) })
            if(!response.ok) throw new Error('Chat status unavailable')
            const { count } = await response.json()
            if(!Number.isSafeInteger(count) || count < 0) throw new Error('Invalid chat status')
            draw(`${count} 人在线`, count ? finish.ice : finish.silver)
        }
        catch
        {
            draw('状态暂不可用', finish.silver)
        }
        finally
        {
            inFlight = false
        }
    })
    return badge
}

function bubbleGeometry()
{
    const outline = new THREE.Shape()
    outline.moveTo(-.82, -.23)
    outline.quadraticCurveTo(-.82, -.43, -.61, -.43)
    outline.lineTo(-.46, -.43)
    outline.lineTo(-.57, -.69)
    outline.lineTo(-.12, -.43)
    outline.lineTo(.61, -.43)
    outline.quadraticCurveTo(.82, -.43, .82, -.23)
    outline.lineTo(.82, .24)
    outline.quadraticCurveTo(.82, .45, .61, .45)
    outline.lineTo(-.61, .45)
    outline.quadraticCurveTo(-.82, .45, -.82, .24)
    outline.closePath()
    return new THREE.ExtrudeGeometry(outline, {
        depth: .09, bevelEnabled: true, bevelSize: .045, bevelThickness: .045, bevelSegments: 2
    }).rotateX(Math.PI / 2)
}

export default class ChatSection
{
    constructor({ x, y, areas, physics, renderer, camera, time, sharedCars })
    {
        this.container = new THREE.Group()
        this.container.name = '聊天室通信终端'
        this.container.position.set(x, y, 0)
        this.container.rotation.z = yaw
        const body = new THREE.MeshBasicMaterial({ color: finish.ink })
        const bevel = new THREE.MeshBasicMaterial({ color: finish.silver })
        const blue = new THREE.MeshBasicMaterial({ color: finish.blue, toneMapped: false })
        const glass = new THREE.MeshBasicMaterial({ color: finish.fog })
        const luminousEdge = new THREE.MeshBasicMaterial({ color: finish.ice })
        const shadow = new THREE.MeshBasicMaterial({ color: finish.ink, transparent: true, opacity: .17, depthWrite: false })
        mesh(this.container, new THREE.CircleGeometry(1.92, 32).scale(1, .78, 1), shadow, .16, .19, .017)

        const disc = (radius, bottom, height, z, material) =>
            mesh(this.container, new THREE.CylinderGeometry(radius, bottom, height, 48).rotateX(Math.PI / 2), material, 0, 0, z)
        const base = disc(1.53, 1.65, .23, .13, body)
        disc(1.36, 1.53, .17, .33, bevel)
        disc(1.24, 1.29, .07, .45, blue)
        disc(1.16, 1.25, .13, .55, body)
        disc(.88, 1.12, .18, .69, glass)
        const ring = mesh(this.container, new THREE.TorusGeometry(1.28, .022, 6, 48), luminousEdge, 0, 0, .66)
        ring.scale.y = .98

        const pedestal = mesh(this.container, new THREE.BoxGeometry(2.64, .52, .67), [bevel, body, bevel, body, bevel, body], 0, -.29, .97)
        const label = mesh(this.container, new THREE.PlaneGeometry(2.46, .61), labelMaterial(), 0, -.557, 1.00)
        label.rotation.x = Math.PI / 2

        const beacon = new THREE.Group()
        beacon.position.z = 2.22
        this.container.add(beacon)
        const icon = mesh(beacon, bubbleGeometry(), [blue, luminousEdge], 0, 0, 0)
        icon.name = '悬浮对话图标'
        const status = createOnlineStatus(time, camera, this.container.position)
        beacon.add(status)
        for(const dot of [-.41, 0, .41])
            mesh(beacon, new THREE.SphereGeometry(.091, 12, 8), body, dot, -.16, .035)

        const orbit = mesh(this.container, new THREE.TorusGeometry(1.19, .026, 6, 40, Math.PI * 1.45), blue, 0, 0, 1.71)
        orbit.scale.y = .79
        const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
        time.on('tick', () =>
        {
            const seconds = motion.matches ? 0 : time.elapsed * .001
            beacon.position.z = 2.22 + Math.sin(seconds * 2.1) * .12
            orbit.rotation.z = seconds * .47
        })

        const collider = new CANNON.Body({ mass: 0 })
        collider.addShape(new CANNON.Box(new CANNON.Vec3(1.42, 1.37, .58)))
        collider.position.set(x, y, .58)
        collider.quaternion.setFromAxisAngle(new CANNON.Vec3(0, 0, 1), yaw)
        physics.world.addBody(collider)

        let lastOpenedAt = -Infinity
        const enter = () =>
        {
            const now = performance.now()
            // The hit area and the model can both receive the same gesture.
            if(now - lastOpenedAt < 500) return
            lastOpenedAt = now
            window.open(mapChatURL(sharedCars?.profile?.name), '_blank', 'noopener')
        }
        const approach = new THREE.Vector2(.72, -2.75).add(new THREE.Vector2(x, y))
        areas.add({ position: approach, halfExtents: new THREE.Vector2(1.62, 1.11) }).on('interact', enter)

        const canvas = renderer.domElement
        const pointer = new THREE.Vector2()
        const press = new THREE.Vector2()
        const raycaster = new THREE.Raycaster()
        canvas.addEventListener('pointerdown', event => press.set(event.clientX, event.clientY))
        canvas.addEventListener('pointerup', event =>
        {
            if(event.button !== 0 || press.distanceTo(pointer.set(event.clientX, event.clientY)) > 7) return
            const rect = canvas.getBoundingClientRect()
            pointer.set((event.clientX - rect.left) * 2 / rect.width - 1, 1 - (event.clientY - rect.top) * 2 / rect.height)
            raycaster.setFromCamera(pointer, camera.instance)
            if(raycaster.intersectObjects([icon, status, pedestal, label, base]).length) enter()
        })
    }
}
