import { finish, labelFont, panel } from './sceneInterface.js'
import * as THREE from 'three'

const tau = Math.PI * 2

function texture(width, height, draw)
{
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    draw(canvas.getContext('2d'), width, height)
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    return map
}

function polygon(ctx, vertices)
{
    ctx.beginPath()
    vertices.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y))
    ctx.closePath()
}

function nameplate(label, landmark)
{
    const width = Math.max(374, label.length * 57 + 136)
    const map = texture(width, 126, (ctx, w, h) =>
    {
        const cy = h / 2
        panel(ctx, 2, 3, w - 4, h - 6, 36, finish.edge)
        panel(ctx, 4, 4, w - 8, h - 10, 34, landmark ? finish.ink : finish.white)
        panel(ctx, 21, cy - 35, 70, 70, 35, landmark ? finish.blue : finish.fog)
        ctx.strokeStyle = landmark ? finish.white : finish.blue
        ctx.lineWidth = 7
        ctx.lineCap = 'round'
        ctx.lineJoin = 'round'
        ctx.beginPath()
        if(landmark)
        {
            ctx.arc(56, cy - 4, 13, Math.PI * .18, Math.PI * .82, true)
            ctx.lineTo(56, cy + 17)
            ctx.closePath()
        }
        else
        {
            // The plate faces the camera. The floor arrow gives the world-space heading.
            ctx.moveTo(42, cy + 11)
            ctx.lineTo(53, cy + 11)
            ctx.lineTo(60, cy - 11)
            ctx.lineTo(70, cy - 11)
        }
        ctx.stroke()
        ctx.fillStyle = landmark ? finish.white : finish.ink
        ctx.font = labelFont(52)
        ctx.textBaseline = 'middle'
        ctx.textAlign = 'center'
        ctx.fillText(label, (w + 88) / 2, cy + 2, w - 128)
    })
    const plate = new THREE.Sprite(new THREE.SpriteMaterial({ map, depthWrite: false }))
    plate.name = label
    plate.scale.set(width / 96, 126 / 96, 1)
    return plate
}

function beamMaterial()
{
    const map = texture(128, 128, (ctx, w, h) =>
    {
        const gradient = ctx.createLinearGradient(0, 0, 0, h)
        gradient.addColorStop(0, 'rgba(75,151,238,0)')
        gradient.addColorStop(.72, 'rgba(76,154,241,.18)')
        gradient.addColorStop(1, 'rgba(162,204,253,.7)')
        ctx.fillStyle = gradient
        ctx.fillRect(0, 0, w, h)
        ctx.globalCompositeOperation = 'source-atop'
        for(const x of [4, 7, 41, 82, 85, 116])
        {
            ctx.fillStyle = 'rgba(224,237,252,.6)'
            ctx.fillRect(x, 0, 2, h)
        }
    })
    return new THREE.MeshBasicMaterial({ map, transparent: true, depthWrite: false, side: THREE.DoubleSide })
}

function disc(bottom, top, height, material)
{
    const mesh = new THREE.Mesh(new THREE.CylinderGeometry(top, bottom, height, 12), material)
    mesh.rotation.x = Math.PI / 2
    return mesh
}

function ring(inner, outer, material)
{
    return new THREE.Mesh(new THREE.RingGeometry(inner, outer, 48), material)
}

export default class RoadSigns
{
    constructor(time, camera)
    {
        this.container = new THREE.Group()
        this.container.name = '地图路标'
        this.signs = []
        this.motion = window.matchMedia('(prefers-reduced-motion: reduce)')
        this.housing = new THREE.MeshBasicMaterial({ color: finish.ink })
        this.rim = new THREE.MeshBasicMaterial({ color: finish.silver })
        this.light = new THREE.MeshBasicMaterial({ color: finish.ice, side: THREE.DoubleSide })
        this.beam = beamMaterial()
        const poolMap = texture(96, 96, (ctx, w, h) =>
        {
            const gradient = ctx.createRadialGradient(w / 2, h / 2, 0, w / 2, h / 2, w / 2)
            gradient.addColorStop(0, 'rgba(221,236,255,.93)')
            gradient.addColorStop(.43, 'rgba(77,158,246,.56)')
            gradient.addColorStop(1, 'rgba(77,158,246,0)')
            ctx.fillStyle = gradient
            ctx.fillRect(0, 0, w, h)
        })
        this.aura = new THREE.Sprite(new THREE.SpriteMaterial({ map: poolMap, depthWrite: false, opacity: .65 }))
        const map = texture(320, 160, ctx =>
        {
            ctx.lineJoin = 'round'
            // A shaft and two trailing chevrons remain readable from either approach.
            for(const vertices of [
                [[14, 49], [35, 49], [60, 80], [35, 111], [14, 111], [38, 80]],
                [[66, 49], [87, 49], [112, 80], [87, 111], [66, 111], [90, 80]],
                [[127, 61], [218, 61], [205, 22], [305, 80], [205, 138], [218, 99], [127, 99]]
            ])
            {
                polygon(ctx, vertices)
                ctx.lineWidth = 12
                ctx.strokeStyle = finish.white
                ctx.stroke()
                ctx.fillStyle = finish.blue
                ctx.fill()
            }
        })
        this.arrow = new THREE.Mesh(new THREE.PlaneGeometry(3.2, 1.6),
            new THREE.MeshBasicMaterial({ map, transparent: true, depthWrite: false }))
        this.foot = disc(.63, .54, .16, this.housing)
        this.ring = ring(.37, .46, this.light)
        time.on('tick', () =>
        {
            const seconds = this.motion.matches ? 0 : time.elapsed * .001
            this.beam.opacity = .80 + .19 * Math.cos(seconds * 2)
            const focus = camera.buildOrbit?.target ?? (camera.mode === 'free' ? camera.orbitControls.target : camera.target)
            for(const sign of this.signs)
            {
                const { x, y } = sign.root.position
                sign.root.visible = Math.hypot(focus.x - x, focus.y - y) < 58
                if(!sign.root.visible) continue
                const phase = seconds * 1.8 + sign.phase
                sign.plate.position.z = sign.height + Math.sin(phase) * .075
                if(sign.pointer) sign.pointer.position.x = 2.18 + .16 * Math.sin(phase)
                if(sign.orbit)
                {
                    sign.orbit.rotation.z = seconds * .65
                    sign.pulse.scale.setScalar(1 + .09 * Math.sin(phase))
                    sign.pulse.material.opacity = .64 + .28 * Math.cos(phase)
                }
            }
        })
    }

    add(label, x, y, heading)
    {
        const root = new THREE.Group()
        root.position.set(x, y, 0)
        this.container.add(root)
        const plate = nameplate(label, !heading)
        const sign = { root, plate, phase: this.signs.length * .87, height: heading ? 1.92 : 4.15 }
        plate.position.z = sign.height
        root.add(plate)
        if(heading)
        {
            const axis = new THREE.Group()
            axis.rotation.z = Math.atan2(heading.y, heading.x)
            const pointer = this.arrow.clone()
            pointer.position.set(2.18, 0, .18)
            axis.add(pointer)
            root.add(axis)
            sign.pointer = pointer
            const foot = this.foot.clone()
            foot.position.z = .09
            const halo = this.ring.clone()
            halo.position.z = .18
            const shaft = disc(.35, .19, 1.43, this.beam)
            shaft.position.z = .90
            root.add(foot, halo, shaft)
        }
        else
        {
            plate.scale.multiplyScalar(1.28)
            this.addBeacon(sign)
        }
        this.signs.push(sign)
        return root
    }

    addBeacon(sign)
    {
        const { root } = sign
        const base = disc(1.52, 1.38, .26, this.housing)
        base.position.z = .14
        const collar = disc(1.32, 1.22, .13, this.rim)
        collar.position.z = .33
        const lens = disc(1.19, 1.1, .1, this.housing)
        lens.position.z = .44
        const halo = ring(.94, 1.04, this.light)
        halo.position.z = .501
        const pulse = ring(.69, .75, new THREE.MeshBasicMaterial({ color: finish.blue, transparent: true, depthWrite: false }))
        pulse.position.z = .51
        sign.pulse = pulse
        const column = disc(.97, .70, 3.06, this.beam)
        column.position.z = 2.04
        const glow = this.aura.clone()
        glow.scale.set(2.4, 3.2, 1)
        glow.position.z = 1.96
        root.add(base, collar, lens, halo, pulse, column, glow)

        const orbit = new THREE.Group()
        const positions = [], indices = []
        for(let i = 0; i <= 68; i++)
        {
            const t = i / 68, a = t * tau * 1.65, r = .98 - t * .43
            const x = Math.cos(a) * r, y = Math.sin(a) * r, z = .52 + 2.93 * t
            positions.push(x, y, z, x, y, z + .10 * Math.sin(Math.PI * t))
            if(i) { const k = 2 * i; indices.push(k - 2, k - 1, k, k, k - 1, k + 1) }
        }
        const ribbon = new THREE.BufferGeometry()
        ribbon.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3))
        ribbon.setIndex(indices)
        orbit.add(new THREE.Mesh(ribbon, this.light))
        const sparks = new THREE.InstancedMesh(new THREE.OctahedronGeometry(1), this.light, 12)
        const particle = new THREE.Object3D()
        for(let i = 0; i < sparks.count; i++)
        {
            const a = i * 2.4, r = .7 + (i % 3) * .19
            particle.position.set(r * Math.cos(a), r * Math.sin(a), .66 + i * .24)
            particle.scale.set(.045, .045, .10)
            particle.updateMatrix()
            sparks.setMatrixAt(i, particle.matrix)
        }
        orbit.add(sparks)
        root.add(orbit)
        sign.orbit = orbit
    }
}
