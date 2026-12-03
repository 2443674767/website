import * as THREE from 'three'
import CANNON from 'cannon'
import { labelFont } from '../sceneInterface.js'

const yaw = .58
const colors = { ink: '#1d2940', blue: '#324fc1', cream: '#fff2ce', coral: '#f76951', mint: '#9fe8b9' }

function display(width, height, draw)
{
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    draw(canvas.getContext('2d'), width, height)
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    return new THREE.MeshBasicMaterial({ map, toneMapped: false })
}

function cabinet()
{
    const group = new THREE.Group()
    const paint = Object.fromEntries(Object.entries(colors).map(([name, color]) =>
        [name, new THREE.MeshBasicMaterial({ color })]))
    function part(geometry, material, x, y, z)
    {
        const mesh = new THREE.Mesh(geometry, material)
        mesh.position.set(x, y, z)
        group.add(mesh)
        return mesh
    }
    function box(w, d, h, material, x, y, z)
    {
        return part(new THREE.BoxGeometry(w, d, h), material, x, y, z)
    }

    // The two side panels follow the silhouette from the kick plate to the marquee.
    const outline = new THREE.Shape()
    const profile = [[-.68,.07],[.73,.07],[.73,3.93],[-.50,3.93],[-.64,3.48],
        [-.16,3.39],[-.51,2.14],[-.97,2.07],[-.97,1.83],[-.68,1.64]]
    profile.forEach(([y,z], index) => index ? outline.lineTo(y,z) : outline.moveTo(y,z))
    outline.closePath()
    const side = new THREE.ExtrudeGeometry(outline, { depth: .12, bevelEnabled: false })
    side.applyMatrix4(new THREE.Matrix4().makeBasis(
        new THREE.Vector3(0,1,0), new THREE.Vector3(0,0,1), new THREE.Vector3(1,0,0)
    ))
    part(side, [paint.blue, paint.coral], -1.39, 0, 0)
    part(side, [paint.blue, paint.coral], 1.27, 0, 0)
    box(2.55, 1.34, 1.85, paint.ink, 0, .015, .97)
    box(2.55, .7, 1.89, paint.ink, 0, .36, 2.83)
    box(2.55, 1.64, .20, paint.blue, 0, -.11, 1.98)
    box(2.53, 1.22, .43, paint.ink, 0, .10, 3.67)
    box(.42, .055, .52, paint.blue, .44, -.68, 1.10)
    box(.24, .065, .055, paint.cream, .44, -.714, 1.21)

    const screenMaterial = display(384, 216, (ctx, w, h) =>
    {
        ctx.fillStyle = '#16283b'
        ctx.fillRect(0,0,w,h)
        ctx.fillStyle = '#294453'
        for(let y = 15; y < h; y += 24)
            for(let x = 15; x < w; x += 24) ctx.fillRect(x,y,3,3)
        ctx.fillStyle = colors.mint
        for(const [x,y] of [[2,6],[3,6],[4,6],[4,5],[4,4],[5,4],[6,4],[7,4],[7,3],[7,2],[8,2],[9,2]])
            ctx.fillRect(x * 24, y * 24, 22, 22)
        ctx.fillStyle = colors.ink
        ctx.fillRect(9 * 24 + 13, 2 * 24 + 4, 5, 5)
        ctx.fillStyle = colors.coral
        ctx.fillRect(12 * 24, 2 * 24, 18, 18)
    })
    const glass = part(new THREE.PlaneGeometry(2.30, 1.27), screenMaterial, 0, -.38, 2.77)
    glass.rotation.x = 1.30
    glass.name = '街机屏幕'

    const marquee = display(640, 128, (ctx, w, h) =>
    {
        ctx.fillStyle = colors.cream
        ctx.fillRect(0,0,w,h)
        ctx.fillStyle = colors.ink
        ctx.font = labelFont(93, 800)
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText('小游戏厅', w/2, h/2 + 2)
    })
    const sign = part(new THREE.PlaneGeometry(2.48, .46), marquee, 0, -.525, 3.68)
    sign.rotation.x = Math.PI / 2
    const stick = part(new THREE.CylinderGeometry(.046,.06,.35,10).rotateX(Math.PI/2),
        paint.cream, -.66, -.62, 2.25)
    stick.name = '摇杆'
    part(new THREE.SphereGeometry(.16,12,8), paint.coral, -.66, -.62, 2.43)
    const button = new THREE.CylinderGeometry(.14,.15,.09,14).rotateX(Math.PI/2)
    part(button, paint.cream, .38, -.70, 2.12)
    part(button, paint.coral, .80, -.53, 2.12)
    return group
}

export default class ArcadeSection
{
    constructor({ x, y, physics, areas, renderer, camera })
    {
        this.container = cabinet()
        this.container.name = '小游戏厅街机'
        this.container.position.set(x, y, 0)
        this.container.rotation.z = yaw

        const collider = new CANNON.Body({ mass: 0 })
        collider.addShape(new CANNON.Box(new CANNON.Vec3(1.38,.78,1.96)))
        collider.position.set(x, y, 1.96)
        collider.quaternion.setFromAxisAngle(new CANNON.Vec3(0,0,1), yaw)
        physics.world.addBody(collider)

        const approach = new THREE.Vector2(x + 3.7 * Math.sin(yaw), y - 3.7 * Math.cos(yaw))
        const area = areas.add({ position: approach, halfExtents: new THREE.Vector2(1.7,1.35) })
        let lastOpened = -Infinity
        const enter = () =>
        {
            const now = performance.now()
            if(now - lastOpened < 400) return
            lastOpened = now
            window.location.assign('/games/')
        }
        area.on('interact', enter)

        const canvas = renderer.domElement
        const caster = new THREE.Raycaster()
        const pointer = new THREE.Vector2()
        let press = null
        canvas.addEventListener('pointerdown', event =>
        {
            press = event.isPrimary && event.button === 0
                ? { id: event.pointerId, x: event.clientX, y: event.clientY } : null
        })
        canvas.addEventListener('pointermove', event =>
        {
            if(press && Math.hypot(event.clientX - press.x, event.clientY - press.y) > 7) press = null
        })
        canvas.addEventListener('pointercancel', () => { press = null })
        canvas.addEventListener('pointerup', event =>
        {
            if(press?.id !== event.pointerId) return
            press = null
            const rect = canvas.getBoundingClientRect()
            pointer.set((event.clientX - rect.left) / rect.width * 2 - 1,
                1 - (event.clientY - rect.top) / rect.height * 2)
            caster.setFromCamera(pointer, camera.instance)
            if(caster.intersectObjects([this.container, area.mouseMesh]).length) enter()
        })
    }
}
