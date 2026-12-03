import { finish, labelFont, panel } from '../sceneInterface.js'
import * as THREE from 'three'
import createCourtyardDecorations from './courtyardDecorations.js'

export default class InformationSection
{
    constructor(_options)
    {
        // Options
        this.time = _options.time
        this.resources = _options.resources
        this.objects = _options.objects
        this.areas = _options.areas
        this.tiles = _options.tiles
        this.debug = _options.debug
        this.x = _options.x
        this.y = _options.y
        this.exhibit = this.resources.items.informationStaticBase.parser.json.asset.extras?.contactExhibit

        // Set up
        this.container = new THREE.Object3D()
        this.container.matrixAutoUpdate = false

        this.setStatic()
        this.setLinks()
        this.setTiles()
    }

    setStatic()
    {
        this.objects.add({
            base: this.resources.items.informationStaticBase.scene,
            collision: this.resources.items.informationStaticCollision.scene,
            floorShadowTexture: this.resources.items.informationStaticFloorShadowTexture,
            offset: new THREE.Vector3(this.x, this.y, 0),
            mass: 0
        })

        if(this.exhibit?.gates?.length)
        {
            this.objects.add({
                ...createCourtyardDecorations(this.exhibit.gates),
                offset: new THREE.Vector3(this.x, this.y, 0),
                mass: 0
            })
        }
    }

    makeLabel(text, active)
    {
        const canvas = document.createElement('canvas')
        canvas.width = 256
        canvas.height = 64
        const ctx = canvas.getContext('2d')
        panel(ctx, 20, 2, 216, 60, 30, finish.edge)
        panel(ctx, 22, 4, 212, 56, 28, active ? finish.white : finish.fog)
        ctx.fillStyle = active ? finish.blue : finish.secondary
        ctx.font = labelFont(38)
        ctx.textBaseline = 'middle'
        ctx.textAlign = 'center'
        ctx.fillText(text, 128, 32)
        const texture = new THREE.CanvasTexture(canvas)
        texture.colorSpace = THREE.SRGBColorSpace
        return texture
    }

    setLinks()
    {
        // Set up
        this.links = {}
        // Model-space positions are shared with the ten-slot courtyard.
        this.links.x = this.exhibit?.firstX ?? 1.95
        this.links.y = this.exhibit?.interactionY ?? -1.5
        this.links.halfExtents = {}
        this.links.halfExtents.x = 1
        this.links.halfExtents.y = 1
        this.links.distanceBetween = this.exhibit?.spacing ?? 2.4
        this.links.labelWidth = this.links.halfExtents.x * 2 + 1
        this.links.labelGeometry = new THREE.PlaneGeometry(this.links.labelWidth, this.links.labelWidth * 0.25, 1, 1)
        this.links.labelOffset = - 1.6
        this.links.items = []

        this.links.container = new THREE.Object3D()
        this.links.container.matrixAutoUpdate = false
        this.container.add(this.links.container)

        // The driving guide exposes the same controls to keyboard and screen-reader users.
        this.links.options = [
            { label: 'GitHub', control: document.querySelector('[data-contact="github"]') },
            { label: '163 邮箱', control: document.querySelector('[data-contact="mail"]') },
            { label: '微信', control: document.querySelector('[data-contact="wechat"]') },
            { label: 'TikTok' }
        ]

        // Create each link
        let i = 0
        for(const _option of this.links.options)
        {
            // Set up
            const item = {}
            item.x = this.x + this.links.x + this.links.distanceBetween * i
            item.y = this.y + this.links.y

            // Create area
            item.area = this.areas.add({
                position: new THREE.Vector2(item.x, item.y),
                halfExtents: new THREE.Vector2(this.links.halfExtents.x, this.links.halfExtents.y),
                active: Boolean(_option.control),
                hasKey: Boolean(_option.control)
            })
            if(_option.control)
            {
                item.area.on('interact', () => _option.control.click())
            }

            // Texture
            item.texture = this.makeLabel(_option.label, Boolean(_option.control))
            item.texture.magFilter = THREE.LinearFilter
            item.texture.minFilter = THREE.LinearFilter

            // Create label
            item.labelMesh = new THREE.Mesh(this.links.labelGeometry, new THREE.MeshBasicMaterial({ wireframe: false, map: item.texture, depthTest: true, depthWrite: false, transparent: true }))
            item.labelMesh.position.x = item.x + this.links.labelWidth * 0.5 - this.links.halfExtents.x
            item.labelMesh.position.y = item.y + this.links.labelOffset
            item.labelMesh.matrixAutoUpdate = false
            item.labelMesh.updateMatrix()
            this.links.container.add(item.labelMesh)

            // Save
            this.links.items.push(item)

            i++
        }
    }

    setTiles()
    {
        this.tiles.add({
            // The crossroads supply the first two approach tiles.
            start: new THREE.Vector2(this.x + (this.exhibit?.roadX ?? -1.2), this.y + 9.5),
            delta: new THREE.Vector2(0, -24)
        })
    }
}
