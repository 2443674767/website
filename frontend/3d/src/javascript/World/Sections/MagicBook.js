import { finish } from '../sceneInterface.js'
import * as THREE from 'three'

const pageWidth = 2.85
const pageHeight = 3.7
const leafColumns = 32
const leafRows = 12
const turnDuration = 640
const paperArch = u => .17 * Math.sin(Math.PI * u) - .045 * Math.exp(-u * 17)

export default class MagicBook
{
    constructor(container, camera, time, doorHinge, noticeBoard)
    {
        this.noticeBoard = noticeBoard
        this.hinge = doorHinge
        this.container = container
        this.camera = camera
        this.reduced = matchMedia('(prefers-reduced-motion: reduce)')
        this.view = {
            center: container.position.clone().add(new THREE.Vector3(-1, -2.3, 2.15)),
            normal: new THREE.Vector3(.34, -1, .48).normalize(), width: 20, height: 11
        }
        // The door face sits at y = -.64, in the section's Z-up coordinates.
        this.door = new THREE.Vector3(-3.55, -.17, 1.68)
        this.sill = new THREE.Vector3(-3.55, -3.5, 1.9)
        this.bend = new THREE.Vector3()
        this.goal = new THREE.Vector3()
        this.path = new THREE.CubicBezierCurve3(this.door.clone(), this.sill, this.bend, this.goal)
        this.trailPoint = new THREE.Vector3()
        this.fromDoor = new THREE.Quaternion().setFromEuler(new THREE.Euler(1.32, .28, -.32, 'ZXY'))
        this.frame = new THREE.Group()
        this.frame.name = 'bookshop-flight'
        this.frame.visible = false
        container.add(this.frame)
        this.book = new THREE.Group()
        this.frame.add(this.book)
        this.paper = this.makePaperTexture()
        this.left = this.makeHalf(-1)
        this.right = this.makeHalf(1)
        const leaf = new THREE.PlaneGeometry(pageWidth + .14, pageHeight + .15, leafColumns, leafRows)
        leaf.setAttribute('color', new THREE.Float32BufferAttribute(leaf.attributes.position.count * 3, 3))
        leaf.attributes.position.setUsage(THREE.DynamicDrawUsage)
        leaf.attributes.color.setUsage(THREE.DynamicDrawUsage)
        this.leaf = new THREE.Mesh(leaf, new THREE.MeshBasicMaterial({
            map: this.paper, side: THREE.DoubleSide, vertexColors: true
        }))
        this.leaf.frustumCulled = false
        this.leaf.visible = false
        this.book.add(this.leaf)
        const spine = new THREE.Mesh(
            new THREE.BoxGeometry(.18, 4.13, .22),
            new THREE.MeshBasicMaterial({ color: finish.ink }))
        this.book.add(spine)

        const sheet = new THREE.PlaneGeometry(3.35, 4.15, 20, 24)
        const vertices = sheet.attributes.position
        for(let i = 0; i < vertices.count; i++)
            vertices.setZ(i, .09 * Math.cos(vertices.getY(i) * 2) + .045 * vertices.getX(i) ** 2)
        this.notice = new THREE.Mesh(sheet, new THREE.MeshBasicMaterial({ map: this.paper, side: THREE.DoubleSide }))
        this.frame.add(this.notice)
        const seal = new THREE.Mesh(new THREE.CylinderGeometry(.12, .14, .07, 12),
            new THREE.MeshBasicMaterial({ color: finish.blue }))
        seal.rotation.x = Math.PI / 2
        seal.position.set(0, 1.8, .13)
        this.notice.add(seal)

        const stars = new THREE.BufferGeometry()
        this.positions = new Float32Array(88 * 3)
        stars.setAttribute('position', new THREE.BufferAttribute(this.positions, 3))
        const gradient = document.createElement('canvas')
        gradient.width = gradient.height = 48
        const context = gradient.getContext('2d')
        const glow = context.createRadialGradient(24, 24, 0, 24, 24, 23)
        glow.addColorStop(0, finish.white)
        glow.addColorStop(.2, finish.ice)
        glow.addColorStop(.5, '#69aaff66')
        glow.addColorStop(1, '#69aaff00')
        context.fillStyle = glow
        context.fillRect(0, 0, 48, 48)
        this.sparkles = new THREE.Points(stars, new THREE.PointsMaterial({
            map: new THREE.CanvasTexture(gradient), size: .18, transparent: true,
            blending: THREE.AdditiveBlending, depthWrite: false, opacity: 0
        }))
        this.sparkles.frustumCulled = false
        this.sparkles.visible = false
        container.add(this.sparkles)
        time.on('tick', () => { if(this.stage) this.update(time.delta) })
        this.observer = new ResizeObserver(() => { if(this.stage) this.measure() })
    }

    makeHalf(side)
    {
        const hinge = new THREE.Group()
        this.book.add(hinge)
        const piece = (width, height, depth, x, y, z, color) =>
        {
            const mesh = new THREE.Mesh(new THREE.BoxGeometry(width, height, depth),
                new THREE.MeshBasicMaterial({ color }))
            mesh.position.set(side * x, y, z)
            hinge.add(mesh)
            return mesh
        }
        piece(3.18, 4.16, .14, 1.58, 0, -.15, finish.ink)
        piece(3.05, 4.02, .045, 1.56, 0, -.24, finish.silver)
        piece(2.98, 3.96, .04, 1.55, 0, -.268, 0x37526c)
        const gem = new THREE.Mesh(new THREE.OctahedronGeometry(.44),
            new THREE.MeshBasicMaterial({ color: finish.ice }))
        gem.position.set(side * 1.57, 0, -.30)
        gem.scale.z = .22
        hinge.add(gem)
        for(const y of [-1.86, 1.86])
        {
            piece(.34, .23, .23, 2.92, y, -.14, finish.edge)
            piece(2.82, .027, .018, 1.55, y * .99, -.295, finish.silver)
        }
        piece(2.98, 3.95, .18, 1.52, 0, 0, finish.fog)
        for(let idx = 0; idx < 4; idx++)
        {
            piece(2.96, 3.92, .015, 1.52, 0, -.073 + idx * .033, idx % 2 ? 0xbcc9d7 : 0xf9fbff)
        }
        const paper = new THREE.PlaneGeometry(pageWidth + .14, pageHeight + .15, 32, 12)
        const profile = paper.getAttribute('position')
        const halfWidth = (pageWidth + .14) / 2
        for(let i = 0; i < profile.count; i++)
        {
            const u = .5 + side * profile.getX(i) / (2 * halfWidth)
            profile.setZ(i, paperArch(u))
        }
        paper.computeVertexNormals()
        const sheet = new THREE.Mesh(paper, new THREE.MeshBasicMaterial({ map: this.paper }))
        sheet.position.set(side * 1.5, 0, .11)
        hinge.add(sheet)
        const ribbon = piece(.16, .64, .026, 1.25, -1.8, .133, finish.blue)
        ribbon.rotation.z = side * -.08
        return hinge
    }

    makePaperTexture()
    {
        const canvas = document.createElement('canvas')
        canvas.width = 192
        canvas.height = 256
        const ctx = canvas.getContext('2d')
        const fill = ctx.createLinearGradient(0, 0, canvas.width, canvas.height)
        fill.addColorStop(0, finish.fog)
        fill.addColorStop(.5, finish.white)
        fill.addColorStop(1, '#d9e2ed')
        ctx.fillStyle = fill
        ctx.fillRect(0, 0, canvas.width, canvas.height)
        ctx.strokeStyle = finish.silver
        ctx.lineWidth = 1
        ctx.strokeRect(9.5, 10.5, canvas.width - 19, canvas.height - 21)
        const texture = new THREE.CanvasTexture(canvas)
        texture.colorSpace = THREE.SRGBColorSpace
        return texture
    }

    summon(stage, id)
    {
        this.stage = stage
        this.stage.dataset.phase = 'flight'
        this.camera.bookshopView = this.view
        this.book.visible = id !== 'friends'
        this.notice.visible = !this.book.visible
        if(this.notice.visible)
        {
            // Board and flight share a parent. Start just in front of the board's right edge.
            this.noticeBoard.updateMatrix()
            this.path.v0.set(this.noticeBoard.geometry.parameters.width / 2, -.22, .06).applyMatrix4(this.noticeBoard.matrix)
        }
        else this.path.v0.copy(this.door)
        this.frame.visible = false
        this.leaf.visible = false
        this.sparkles.visible = false
        this.elapsed = 0
        this.measure()
        this.observer.observe(stage)
    }

    turnPage(direction = 1)
    {
        if(!this.stage || !this.book.visible || this.stage.dataset.phase === 'flight') return
        if(this.reduced.matches)
        {
            this.leaf.visible = false
            this.stage.dataset.phase = 'open'
            return
        }
        const side = direction < 0 ? -1 : 1
        if(!this.leaf.visible)
        {
            this.turnSide = side
            this.turnTime = 0
            this.bendLeaf(0)
            this.leaf.visible = true
            this.stage.dataset.phase = 'turning'
        }
        this.turnVelocity = side === this.turnSide ? 1 : -1
    }

    bendLeaf(progress)
    {
        const { position, color } = this.leaf.geometry.attributes
        const curl = Math.sin(Math.PI * progress)
        const span = (pageWidth + .14) / leafColumns
        for(let row = 0; row <= leafRows; row++)
        {
            const height = .5 - row / leafRows
            let x = .045 * Math.cos(Math.PI * progress)
            let z = .135
            // Accumulate fixed-length strips. The spine leads the outer edge,
            // and the top corner lifts a little sooner than the bottom.
            for(let col = 0; col <= leafColumns; col++)
            {
                const u = col / leafColumns
                const angle = Math.PI * progress + curl * (1.05 - 1.85 * u + height * .45 * u)
                const index = row * (leafColumns + 1) + col
                position.setXYZ(index, this.turnSide * x, height * (pageHeight + .15), z + paperArch(u))
                const shade = 1 - .29 * Math.sin(angle) ** 2
                color.setXYZ(index, shade, shade, shade)
                x += span * Math.cos(angle)
                z += span * Math.sin(angle)
            }
        }
        position.needsUpdate = color.needsUpdate = true
    }

    measure()
    {
        const rect = this.stage.getBoundingClientRect()
        const canvas = this.camera.renderer.domElement.getBoundingClientRect()
        this.centerX = ((rect.left + rect.width / 2 - canvas.left) / canvas.width) * 2 - 1
        this.centerY = 1 - ((rect.top + rect.height / 2 - canvas.top) / canvas.height) * 2
        this.view.width = THREE.MathUtils.clamp(15 * canvas.width / canvas.height, 11, 20)
        const width = this.book.visible ? 6.36 : 3.35
        const pixels = Math.max(1, Math.min((rect.width - 22) / width, (rect.height - 20) / 4.16, 138))
        this.stage.style.setProperty('--paper-width', pixels * (this.book.visible ? pageWidth * 2 : 2.93) + 'px')
        this.stage.style.setProperty('--paper-height', pixels * (this.book.visible ? pageHeight : 3.5) + 'px')
        this.units = pixels * 2 * 6 * Math.tan(THREE.MathUtils.degToRad(this.camera.instance.fov / 2)) / canvas.height
    }

    update(delta)
    {
        const lens = this.camera.instance
        lens.updateWorldMatrix(true, false)
        const halfHeight = 6 * Math.tan(THREE.MathUtils.degToRad(lens.fov / 2))
        this.goal.set(this.centerX * halfHeight * lens.aspect, this.centerY * halfHeight, -6)
        lens.localToWorld(this.goal)
        this.container.worldToLocal(this.goal)
        this.elapsed = this.reduced.matches ? 1980 : Math.min(1980, this.elapsed + delta)
        const p = this.reduced.matches ? 1 : THREE.MathUtils.clamp((this.elapsed - 180) / 1800, 0, 1)
        this.hinge.rotation.z = 1.45 * (this.reduced.matches ? 1 : THREE.MathUtils.smoothstep(this.elapsed, 0, 440))
        const t = THREE.MathUtils.smootherstep(p, 0, 1)
        this.bend.copy(this.goal).lerp(this.path.v1, .48)
        this.bend.x += this.book.visible ? -1.4 : 2.2
        this.bend.z += 1.9
        this.path.getPoint(t, this.frame.position)
        this.frame.visible = true
        this.frame.scale.setScalar(THREE.MathUtils.lerp(.28, this.units, t))
        this.frame.quaternion.slerpQuaternions(this.fromDoor, lens.quaternion, t)
        this.frame.rotateZ(Math.sin(t * Math.PI * 2) * (this.book.visible ? .24 : .52))
        const unfold = THREE.MathUtils.smoothstep(p, .39, .93)
        this.left.rotation.y = -(Math.PI - .16) * (1 - unfold)
        this.left.position.x = -.04
        this.right.position.x = .04
        this.sparkles.visible = p > 0 && p < 1
        if(this.sparkles.visible)
        {
            this.sparkles.material.opacity = .88 * Math.sin(p * Math.PI)
            for(let i = 0; i < this.positions.length / 3; i++)
            {
                const tail = i / (this.positions.length / 3)
                const lag = Math.min(t, tail * .16)
                const age = t - lag
                const point = this.path.getPoint(age, this.trailPoint)
                const spiral = i * 2.399 + p * 9
                const radius = Math.min(t * 3, 1) * (.08 + .46 * tail)
                point.x += Math.cos(spiral) * radius
                point.z += Math.sin(spiral) * radius
                point.toArray(this.positions, i * 3)
            }
            this.sparkles.geometry.attributes.position.needsUpdate = true
        }
        if(p === 1 && this.stage.dataset.phase === 'flight') this.stage.dataset.phase = 'open'
        if(this.leaf.visible)
        {
            this.turnTime += delta * this.turnVelocity
            if(this.reduced.matches || this.turnTime >= turnDuration || this.turnTime <= 0 && this.turnVelocity < 0)
            {
                this.leaf.visible = false
                this.stage.dataset.phase = 'open'
            }
            else this.bendLeaf(THREE.MathUtils.smoothstep(this.turnTime, 0, turnDuration))
        }
    }

    stop()
    {
        this.observer.disconnect()
        this.hinge.rotation.z = 0
        this.stage = null
        this.leaf.visible = false
        this.frame.visible = this.sparkles.visible = false
        if(this.camera.bookshopView === this.view) this.camera.bookshopView = null
    }
}
