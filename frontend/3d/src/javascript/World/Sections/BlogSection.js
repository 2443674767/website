import { finish, labelFont, panel } from '../sceneInterface.js'
import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { createBlogPanel } from './BlogPanel.js'
import MagicBook from './MagicBook.js'
import BlogNoticeBoard from './BlogNoticeBoard.js'
import { blogRequest } from '../../blogClient.js'

const ink = 0x254538
const moss = 0x487366
const gold = 0xf7c16d
const ivory = 0xffedcf
const timber = 0x9b5a3c
const brick = 0xbc654d
const paving = 0xe4cba2
const entrances = [
    { id: 'posts', label: '博客文章', x: -6.5, y: -4.3 },
    { id: 'guestbook', label: '访客留言', x: -.7, y: -4.3 },
    { id: 'friends', label: '友链公告栏', x: 8.55, y: -3.8 }
]
const tabs = [...entrances.map(({ id, label }) => [id, label]), ['requirements', '需求书架']]

export default class BlogSection
{
    constructor({ x, y, tiles, roadSigns, areas, controls, objects, time, renderer, camera, shelf })
    {
        this.x = x
        this.y = y
        this.controls = controls
        this.container = new THREE.Group()
        this.container.position.set(x, y, 0)
        this.noticeBoard = new BlogNoticeBoard(8.55, -.62, 2.54)
        this.container.add(this.noticeBoard.mesh)
        this.reader = new MagicBook(this.container, camera, time, this.addDoor(), this.noticeBoard.mesh)
        this.shelf = shelf
        this.panel = createBlogPanel(tabs, this.reader, () => controls.releaseActions(),
            notices => this.noticeBoard.setNotices(notices), this.shelf)
        let nextBoardRefresh = 0
        time.on('tick', () =>
        {
            if(time.elapsed < nextBoardRefresh || Math.hypot(camera.target.x - this.container.position.x, camera.target.y - this.container.position.y) > 22) return
            nextBoardRefresh = time.elapsed + 30000
            const previous = this.noticeBoard.entries
            blogRequest('friends').then(({ items }) =>
            {
                if(previous === this.noticeBoard.entries) this.noticeBoard.setNotices(items.slice(0, 3))
            }).catch(() => { nextBoardRefresh = time.elapsed + 5000 })
        })
        const guideLink = document.querySelector('[data-blog-open]')
        guideLink.addEventListener('click', () => this.panel.open('posts'))
        guideLink.hidden = false
        this.addRoad(tiles, roadSigns)
        this.addScenery(objects)

        shelf.area.on('interact', () => this.panel.open('requirements'))
        const surfaces = [this.noticeBoard.mesh, shelf.container]
        for(const entrance of entrances)
        {
            const area = areas.add({
                position: new THREE.Vector2(x + entrance.x, y + entrance.y),
                halfExtents: new THREE.Vector2(entrance.id === 'friends' ? 2.8 : 2.15, 1.4)
            })
            area.on('interact', () => this.panel.open(entrance.id))
            if(entrance.id === 'friends') continue
            const sign = this.addSign(entrance.label, entrance.x, -2.70, 1.04, 3.63, .86)
            sign.userData.blogArea = entrance.id
            surfaces.push(sign)
        }
        this.bindSurfaces(renderer.domElement, camera, surfaces)
    }

    bindSurfaces(canvas, camera, surfaces)
    {
        const ray = new THREE.Raycaster()
        const pointer = new THREE.Vector2()
        const origin = new THREE.Vector2()
        canvas.addEventListener('pointerdown', event => origin.set(event.clientX, event.clientY))
        canvas.addEventListener('pointerup', event =>
        {
            if(event.button !== 0 || Math.hypot(origin.x - event.clientX, origin.y - event.clientY) > 7) return
            const rect = canvas.getBoundingClientRect()
            pointer.set((event.clientX - rect.left) * 2 / rect.width - 1, 1 - (event.clientY - rect.top) * 2 / rect.height)
            ray.setFromCamera(pointer, camera.instance)
            let hit = ray.intersectObjects(surfaces, true).find(({ object }) => object.visible)?.object
            if(hit?.userData.chatHref)
            {
                location.assign(hit.userData.chatHref)
                return
            }
            while(hit && !hit.userData.blogArea) hit = hit.parent
            if(hit) this.panel.open(hit.userData.blogArea)
        })
    }

    addDoor()
    {
        const hinge = new THREE.Group()
        hinge.position.set(-4.51, -.57, .46)
        this.container.add(hinge)
        const panel = new THREE.Mesh(new THREE.BoxGeometry(1.92, .14, 2.88),
            new THREE.MeshBasicMaterial({ color: ink }))
        panel.position.set(.96, 0, 1.44)
        hinge.add(panel)
        const knob = new THREE.Mesh(new THREE.SphereGeometry(.08, 8, 6),
            new THREE.MeshBasicMaterial({ color: gold }))
        knob.position.set(1.6, -.12, 1.28)
        hinge.add(knob)
        return hinge
    }

    addRoad(tiles, roadSigns)
    {
        const points = [[0, -8], [8, -12], [15, -13.5], [29, -13.5], [this.x + 9, -13.5]]
        for(let i = 1; i < points.length; i++)
        {
            const start = new THREE.Vector2(...points[i - 1])
            const end = new THREE.Vector2(...points[i])
            const delta = end.sub(start)
            tiles.add({ start, delta })
            if(i === 1) roadSigns.add('博客书屋', start.x + 2.9, start.y + .6, delta)
        }
        roadSigns.add('中央广场', -2.6, -10.8, new THREE.Vector2(0, -1))
    }

    addScenery(objects)
    {
        const geometries = []
        const collision = new THREE.Group()
        const base = new THREE.Group()
        const light = new THREE.Vector3(0.5, -0.65, 1).normalize()
        const normal = new THREE.Vector3()
        const tint = new THREE.Color()
        const paint = (indexed, color) =>
        {
            const geometry = indexed.toNonIndexed()
            indexed.dispose()
            const normals = geometry.getAttribute('normal')
            const colors = new Float32Array(normals.count * 3)
            for(let i = 0; i < normals.count; i++)
            {
                normal.fromBufferAttribute(normals, i)
                tint.setHex(color).multiplyScalar(0.61 + 0.39 * Math.max(0, normal.dot(light)))
                tint.toArray(colors, i * 3)
            }
            geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3))
            geometries.push(geometry)
        }
        const box = (x, y, z, w, d, h, color, yaw = 0, tilt = 0) =>
            paint(new THREE.BoxGeometry(w, d, h).rotateX(tilt).rotateZ(yaw).translate(x, y, z), color)
        const solid = (x, y, z, w, d, h) =>
        {
            const shape = new THREE.Object3D()
            shape.name = 'cube'
            shape.position.set(x, y, z)
            shape.scale.set(w, d, h)
            collision.add(shape)
        }
        const tree = (x, y, size) =>
        {
            box(x, y, 1.1, 0.28, 0.28, 2.2, timber)
            paint(new THREE.IcosahedronGeometry(size, 1).scale(1, 1, 1.25).translate(x, y, 2.45), moss)
            paint(new THREE.IcosahedronGeometry(size * 0.68, 0).translate(x + 0.67, y - 0.28, 2.8), 0x72926d)
            solid(x, y, 0.65, 0.45, 0.45, 1.3)
        }

        box(.15, -1.35, -.15, 26.4, 10.1, .28, paving)
        for(let i = -12; i <= 13; i++)
        {
            box(i, -6.37, .035, .91, .21, .05, i % 2 === 0 ? ivory : 0xd7ae83)
        }
        const house = (x, y, z, w, d, h, color, yaw = 0, tilt = 0) =>
            paint(new THREE.BoxGeometry(w, d, h).rotateX(tilt).rotateZ(yaw)
                .translate(x, y, z).scale(1.32, 1, 1.3).translate(-3.55, 0, 0), color)

        house(0, 0.95, 0.19, 10.8, 4.5, 0.38, 0xb6a082)
        // Leave an actual recess behind the hinged door.
        for(const side of [-1, 1])
            house(side * 2.78, 1.34, 1.74, 4.09, 3.65, 2.8, ivory)
        house(0, 1.34, 2.86, 1.48, 3.65, .56, ivory)
        house(0, 1.83, 1.49, 1.55, .18, 2.35, 0x553c37)
        house(0, 1.69, 1.64, 1.5, .20, .09, timber)
        for(let i = 0; i < 5; i++)
            house(-.54 + i * .23, 1.64, 1.86, .17, .14, .34, [ink, gold, moss, brick, ivory][i])
        solid(-3.55, 1.34, 2.02, 12.74, 3.65, 4.03)
        house(0, -0.51, 0.51, 9.8, 0.22, 0.25, timber)
        for(const side of [-1, 1])
        {
            house(side * 3.02, -0.57, 1.83, 2.9, 0.15, 1.48, timber)
            house(side * 3.02, -0.67, 1.83, 2.63, 0.09, 1.22, 0x674638)
            for(let row = 0; row < 2; row++)
            {
                const shelfZ = 1.3 + row * 0.61
                house(side * 3.02, -0.77, shelfZ, 2.85, 0.24, 0.09, timber)
                for(let book = 0; book < 10; book++)
                {
                    const height = 0.24 + (book % 4) * 0.055
                    house(side * 3.02 - 1.1 + book * 0.23, -0.84, shelfZ + 0.04 + height / 2,
                        0.17, 0.12, height, [gold, moss, brick, ivory, 0x6c80a0][(book + row) % 5])
                }
            }
            house(side * 5.22, -0.6, 1.74, 0.22, 0.25, 2.8, timber)
        }

        for(let i = -11; i <= 11; i++)
        {
            const color = i % 2 === 0 ? ink : moss
            house(i * 0.49, 0.01, 3.49, 0.49, 2.8, 0.18, color, 0, 0.32)
            house(i * 0.49, 2.67, 3.49, 0.49, 2.8, 0.18, color, 0, -0.32)
        }
        house(0, 1.34, 3.99, 11.65, 0.24, 0.25, moss)
        house(3.78, 2.12, 4.04, 0.74, 0.7, 1.67, brick)
        house(3.78, 2.12, 4.91, 0.95, 0.87, 0.22, timber)
        house(0, -1.46, 2.94, 4.85, 0.25, 1.03, 0xb4c1ce)
        this.addSign('博客书屋', -3.55, -1.60, 2.94 * 1.3, 6.3, 1.25)
        for(const x of [-10.23, 3.13])
        {
            box(x, -.84, 2.84, .34, .34, .58, 0x614442)
            box(x, -1.03, 2.81, .27, .08, .38, gold)
        }
        box(-11.6, -.2, .28, 1.82, 1.6, .56, brick)
        tree(-11.6, -.2, 1.15)
        tree(12.14, 1.55, 1.3)
        solid(-11.6, -.2, .28, 1.82, 1.6, .56)

        for(const { id, x } of entrances)
        {
            if(id === 'friends') continue
            box(x, -2.58, 1.04, 3.71, .21, .96, 0xb4c1ce)
            for(const leg of [-1.39, 1.39]) box(x + leg, -2.56, .41, .17, .2, .84, timber)
            solid(x, -2.56, .74, 3.71, .26, 1.5)
        }

        // Freestanding notice board beside the bookshop.
        box(8.55, -.48, 2.54, 6.93, .26, 3.49, 0xaab7c7)
        box(8.55, -.43, 4.38, 7.22, .95, .26, 0x526271)
        for(const x of [5.4, 11.7])
        {
            box(x, -.42, 2.13, .28, .37, 4.25, 0x8595a5)
            box(x, -.42, .25, .76, .68, .5, brick)
        }
        solid(8.55, -.48, 2.11, 6.84, .48, 4.22)

        const mesh = new THREE.Mesh(mergeGeometries(geometries), new THREE.MeshBasicMaterial({ vertexColors: true }))
        geometries.forEach(geometry => geometry.dispose())
        mesh.name = 'sceneArt_Blog'
        base.add(mesh)
        objects.add({ base, collision, offset: new THREE.Vector3(this.x, this.y, 0), mass: 0 })
    }

    addSign(label, x, y, z, width, height)
    {
        const canvas = document.createElement('canvas')
        canvas.width = 512
        canvas.height = 128
        const context = canvas.getContext('2d')
        const doorway = label === '博客书屋'
        panel(context, 0, 0, 512, 128, 33, finish.silver)
        panel(context, 3, 3, 506, 122, 30, doorway ? finish.ink : finish.white)
        if(doorway)
        {
            context.strokeStyle = finish.ice
            context.lineWidth = 5
            context.lineJoin = 'round'
            context.beginPath()
            context.moveTo(44, 47)
            context.quadraticCurveTo(58, 44, 70, 52)
            context.quadraticCurveTo(82, 44, 96, 47)
            context.lineTo(96, 79)
            context.quadraticCurveTo(82, 77, 70, 86)
            context.quadraticCurveTo(58, 77, 44, 79)
            context.closePath()
            context.moveTo(70, 52)
            context.lineTo(70, 86)
            context.stroke()
        }
        context.fillStyle = doorway ? finish.white : finish.ink
        context.textAlign = 'center'
        context.textBaseline = 'middle'
        context.font = labelFont(62)
        context.fillText(label, doorway ? 283 : 256, 66, doorway ? 340 : 452)
        const map = new THREE.CanvasTexture(canvas)
        map.colorSpace = THREE.SRGBColorSpace
        const sign = new THREE.Mesh(new THREE.PlaneGeometry(width, height), new THREE.MeshBasicMaterial({ map, transparent: true }))
        sign.rotation.x = Math.PI / 2
        sign.position.set(x, y, z)
        this.container.add(sign)
        return sign
    }

    addShortcut(car, onTeleport)
    {
        const shortcut = document.querySelector('.blog-shortcut')
        const park = (x, y) =>
        {
            const body = car.chassis.body
            body.position.set(x, y, .8)
            body.velocity.setZero()
            body.angularVelocity.setZero()
            body.quaternion.set(0, 0, 0, 1)
            body.aabbNeedsUpdate = true
            body.wakeUp()
            onTeleport()
            this.controls.releaseActions()
            this.controls.camera.pan.reset()
            this.controls.camera.zoom.targetValue = .84
        }
        shortcut.addEventListener('click', () => park(this.container.position.x + 1.2, this.container.position.y - 5.82))
        this.parkShelf = () => park(this.shelf.area.position.x, this.shelf.area.position.y)
        const openShelfLink = () =>
        {
            if(location.hash !== '#requirements') return
            this.parkShelf()
            this.panel.open('requirements')
        }
        window.addEventListener('hashchange', openShelfLink)
        openShelfLink()
        shortcut.hidden = false
    }
}
