import * as THREE from 'three'
import { BuildLayout } from './layout.js'
import { fetchBuildCatalog } from './catalog.js'
import './map-build.css'

const fields = { position:'位置', rotation:'旋转', scale:'缩放' }
const horizontal = new THREE.Vector3(0, 0, 1)

export default class MapBuildMode {
    constructor(world) {
        this.world = world
        this.models = new Map()
        this.generation = 0
        this.ray = new THREE.Raycaster()
        this.plane = new THREE.Plane(horizontal, 0)
        this.mouse = new THREE.Vector2()
        this.ghostMaterial = new THREE.MeshBasicMaterial({color:0x53bbef, transparent:true, opacity:.48, depthWrite:false, side:THREE.DoubleSide})
        this.container = new THREE.Group()
        world.container.add(this.container)
        const light = new THREE.HemisphereLight(0xffffff, 0x9ba7ac, 1.7)
        light.position.set(0, 0, 1)
        const sun = new THREE.DirectionalLight(0xfff4e4, 2.2)
        sun.position.set(-8, -12, 24)
        this.container.add(light, sun)
        this.layout = new BuildLayout({scene:this.container, physics:world.physics.world, materials:world.physics.materials.items})
        this.makePanel()
        this.restore = this.layout.restore().catch(() => { this.storageError = '无法读取本机布局，请检查浏览器存储权限。' })
        world.time.on('tick', () => {
            this.layout.tick()
            if (this.outline) this.outline.update()
        })
        if (location.hash === '#build') this.open()
        window.addEventListener('hashchange', () => { if (location.hash === '#build') this.open() })
    }
    makePanel() {
        this.button = document.createElement('button')
        this.button.className = 'site-arcade build-open'
        this.button.type = 'button'
        this.button.textContent = '建造模式'
        this.button.setAttribute('aria-controls', 'map-build-panel')
        this.button.setAttribute('aria-expanded', 'false')
        this.button.onclick = () => this.open()
        document.querySelector('.map-shortcuts').append(this.button)

        this.surface = document.createElement('div')
        this.surface.className = 'build-surface'
        this.surface.hidden = true
        this.surface.setAttribute('aria-hidden', 'true')
        this.surface.addEventListener('pointerdown', event => this.pointerDown(event))
        this.surface.addEventListener('pointermove', event => this.pointerMove(event))
        this.surface.addEventListener('pointerup', event => this.pointerUp(event))
        this.surface.addEventListener('pointercancel', () => this.interruptGesture())
        window.addEventListener('blur', () => this.interruptGesture())
        document.addEventListener('keydown', event => {
            if (event.key !== 'Escape' || this.panel.hidden) return
            event.preventDefault()
            event.stopPropagation()
            if (this.action) { this.press = null; this.setAction('') }
            else this.close()
        }, true)
        this.world.renderer.domElement.after(this.surface)
        this.panel = document.createElement('section')
        this.panel.className = 'map-build-panel'
        this.panel.id = 'map-build-panel'
        this.panel.setAttribute('aria-labelledby', 'build-title')
        this.panel.hidden = true
        this.panel.innerHTML = `<header><h2 id="build-title">建造模式</h2><button type="button" data-close>完成搭建</button></header>
            <div class="build-content"><div class="build-label-row"><label for="build-model">仓库模型</label><a href="/model-library/">管理模型仓库 ↗</a></div>
            <div class="build-row"><select id="build-model"></select><button type="button" data-place>放置模型</button></div>
            <small class="build-desktop-hint">拖空地旋转视角，右键拖动平移，滚轮缩放。放置时按住 Alt 拖动也可旋转视角。</small>
            <small class="build-touch-hint">单指拖空地旋转视角，双指平移或缩放。</small>
            <label for="build-instance">已放置模型</label><select id="build-instance"></select>
            <div class="build-edit" hidden><div class="build-grid"></div><div class="build-row"><label for="build-physics">碰撞</label>
            <select id="build-physics"><option value="fixed">固定</option><option value="dynamic">可推动</option></select></div>
            <div class="build-row"><button type="button" data-move>点选新位置</button><button type="button" data-delete>删除实例</button></div></div>
            <p data-status role="status"></p><small>布局自动保存在当前浏览器</small></div>`
        document.querySelector('main').append(this.panel)
        const get = selector => this.panel.querySelector(selector)
        this.catalog = get('#build-model')
        this.instances = get('#build-instance')
        this.status = get('[data-status]')
        this.editor = get('.build-edit')
        this.physics = get('#build-physics')
        this.placeButton = get('[data-place]')
        this.inputs = {}
        const grid = get('.build-grid')
        for (const [key, label] of Object.entries(fields)) {
            const row = document.createElement('fieldset')
            const legend = document.createElement('legend')
            legend.textContent = key === 'rotation' ? '旋转（度）' : label
            row.append(legend)
            this.inputs[key] = [...'XYZ'].map((axis, index) => {
                const field = document.createElement('label')
                field.textContent = axis
                const input = document.createElement('input')
                input.type = 'number'
                input.step = 'any'
                input.setAttribute('aria-label', `${label} ${axis}`)
                input.addEventListener('change', () => {
                    const item = this.layout.items.get(this.selected)
                    if (!item) return
                    const values = [...item[key]]
                    values[index] = input.valueAsNumber
                    this.edit({[key]:values})
                })
                field.append(input)
                row.append(field)
                return input
            })
            grid.append(row)
        }
        this.physics.onchange = () => this.edit({fixed:this.physics.value === 'fixed'})
        this.instances.onchange = () => this.select(this.instances.value)
        this.placeButton.onclick = () => this.setAction(this.action === 'add' ? '' : 'add')
        get('[data-move]').onclick = () => this.setAction(this.action === 'move' ? '' : 'move')
        this.catalog.onchange = () => this.setAction('add')
        get('[data-delete]').onclick = () => {
            try { this.layout.remove(this.selected); this.select(''); this.status.textContent = '已删除实例。' }
            catch (error) { this.status.textContent = error.message }
        }
        get('[data-close]').onclick = () => this.close()
        this.panel.onkeydown = event => {
            event.stopPropagation()
        }
        this.panel.addEventListener('focusin', () => this.world.controls.releaseActions())
        for (const kind of ['keyup','mousedown','wheel','mousewheel','touchstart','touchmove'])
            this.panel.addEventListener(kind, event => event.stopPropagation())
    }
    async open() {
        if (!this.panel.hidden) return
        this.panel.hidden = this.surface.hidden = false
        document.body.classList.add('is-building-map')
        this.button.setAttribute('aria-expanded', 'true')
        this.world.controls.releaseActions()
        this.world.camera.enterBuildView(this.surface)
        this.world.camera.buildOrbit.addEventListener('change', () => this.updateGhost())
        this.pointer = {clientX:innerWidth * .42, clientY:innerHeight * .48}
        this.panel.querySelector('[data-close]').focus({preventScroll:true})
        this.setAction('')
        this.select(this.selected)
        this.catalog.disabled = this.placeButton.disabled = true
        this.status.textContent = '正在读取模型仓库…'
        const request = ++this.generation
        try {
            const response = await fetchBuildCatalog()
            if (!response.ok) throw new Error('模型仓库暂时无法读取，请重新打开搭建面板。')
            const {models} = await response.json()
            if (request !== this.generation) return
            this.models = new Map(models.map(model => [model.id, model]))
            this.catalog.replaceChildren(...models.map(model => new Option(model.name, model.id)))
            if (!models.length) this.catalog.append(new Option('仓库暂无模型', ''))
            this.catalog.disabled = this.placeButton.disabled = !models.length
            this.status.textContent = models.length ? '选择模型后，点按「放置模型」。' : '可前往模型仓库创建或上传模型。'
            await this.restore
            if (this.layout.errors.size) await this.layout.retry()
            if (request !== this.generation) return
            this.renderInstances()
            if (this.storageError) this.status.textContent = this.storageError
            else if (this.layout.errors.size) this.status.textContent = '部分模型暂时无法载入，布局已保留。'
        } catch (error) {
            if (request === this.generation) this.status.textContent = error.message
        }
    }
    close() {
        this.generation++
        this.press = null
        this.setAction('')
        this.world.camera.leaveBuildView()
        this.panel.hidden = this.surface.hidden = true
        this.highlight()
        this.button.setAttribute('aria-expanded', 'false')
        document.body.classList.remove('is-building-map')
        this.button.focus({preventScroll:true})
        if (location.hash === '#build') history.replaceState(history.state, '', location.pathname + location.search)
    }
    renderInstances() {
        const options = [new Option('选择地图中的实例', '')]
        for (const item of this.layout.items.values()) {
            const suffix = this.layout.errors.has(item.id) ? ' · 未载入' : ''
            options.push(new Option(`${options.length}. ${item.name}${suffix}`, item.id))
        }
        this.instances.replaceChildren(...options)
        this.instances.value = this.selected || ''
    }
    select(id) {
        this.selected = this.layout.items.has(id) ? id : ''
        this.setAction('')
        this.renderInstances()
        const item = this.layout.items.get(this.selected)
        this.editor.hidden = !item
        if (item) {
            const loaded = this.layout.objects.has(item.id)
            for (const [key, inputs] of Object.entries(this.inputs)) inputs.forEach((input,i) => {
                input.value = item[key][i]
                input.disabled = !loaded
            })
            this.physics.value = item.fixed ? 'fixed' : 'dynamic'
            this.physics.disabled = this.panel.querySelector('[data-move]').disabled = !loaded
        }
        this.highlight()
    }
    highlight() {
        if (this.outline) {
            this.outline.removeFromParent()
            this.outline.dispose()
            this.outline = null
        }
        const entry = this.layout.objects.get(this.selected)
        if (entry && !this.panel.hidden) {
            this.outline = new THREE.BoxHelper(entry.visual, 0x1767af)
            this.container.add(this.outline)
        }
    }
    edit(patch) {
        try {
            this.layout.edit(this.selected, patch)
            this.select(this.selected)
            this.status.textContent = '实例设置已保存。'
        } catch (error) {
            this.select(this.selected)
            this.status.textContent = error.message
        }
    }
    setAction(action) {
        this.placement?.abort()
        this.placement = null
        this.ghost?.removeFromParent()
        this.ghost = null
        if (this.previewAsset) this.layout.release(this.previewAsset)
        this.previewAsset = null
        if (this.movingVisual) this.movingVisual.visible = true
        this.movingVisual = null
        if (this.outline) this.outline.visible = true
        this.dragOffset = null
        this.committing = false
        this.action = action
        this.placeButton.textContent = action === 'add' ? '取消放置' : '放置模型'
        this.panel.querySelector('[data-move]').textContent = action === 'move' ? '取消移动' : '点选新位置'
        this.surface.classList.toggle('is-placing', Boolean(action))
        this.status.textContent = action ? '移动虚影选择落点，点按或拖到目标后松手。' : '拖动已放置的模型可平移，点按可编辑。'
        if (!action) return
        this.placement = new AbortController()
        if (action === 'move') {
            const entry = this.layout.objects.get(this.selected)
            this.movingVisual = entry.visual
            this.elevation = entry.visual.position.z
            this.showGhost(entry.visual)
            entry.visual.visible = false
            if (this.outline) this.outline.visible = false
            return
        }
        this.elevation = 0
        const model = this.models.get(this.catalog.value)
        const asset = this.layout.retain(model)
        this.previewAsset = asset
        const {signal} = this.placement
        this.status.textContent = '正在载入模型虚影…'
        asset.ready.then(() => {
            if (signal.aborted) return
            this.showGhost(asset.visual)
            this.status.textContent = '移动虚影选择落点，点按或拖到目标后松手。'
        }).catch(error => {
            if (signal.aborted) return
            this.setAction('')
            this.status.textContent = error.message
        })
    }
    showGhost(source) {
        this.ghost = source.clone(true)
        if (this.action === 'move') {
            const rotation = this.layout.items.get(this.selected).rotation
            this.ghost.rotation.set(...rotation.map(THREE.MathUtils.degToRad))
        }
        this.ghost.traverse(part => {
            if (part.isMesh) {
                part.material = this.ghostMaterial
                part.castShadow = part.receiveShadow = false
            }
        })
        this.container.add(this.ghost)
        this.updateGhost()
    }
    setRay(point) {
        const bounds = this.surface.getBoundingClientRect()
        this.mouse.set((point.clientX - bounds.left) * 2 / bounds.width - 1, 1 - (point.clientY - bounds.top) * 2 / bounds.height)
        const camera = this.world.camera.instance
        camera.updateMatrixWorld()
        this.ray.setFromCamera(this.mouse, camera)
    }
    planePoint(point, elevation) {
        this.setRay(point)
        this.plane.constant = -elevation
        return this.ray.ray.intersectPlane(this.plane, new THREE.Vector3())
    }
    destination() {
        const point = this.planePoint(this.pointer, this.elevation)
        if (point && this.dragOffset) point.add(this.dragOffset)
        return point
    }
    updateGhost() {
        if (!this.ghost) return
        const point = this.destination()
        this.ghost.visible = Boolean(point)
        if (point) this.ghost.position.copy(point)
    }
    hit(point) {
        this.setRay(point)
        const visuals = Array.from(this.layout.objects.values(), entry => entry.visual)
        let node = this.ray.intersectObjects(visuals, true)[0]?.object
        while (node && !node.userData.buildId) node = node.parent
        return node?.userData.buildId
    }
    interruptGesture() {
        if (this.press?.dragging) this.setAction('')
        this.press = null
    }
    pointerDown(event) {
        const orbit = this.world.camera.buildOrbit
        if (!orbit) return
        if (!event.isPrimary || event.button !== 0) {
            this.interruptGesture()
            return
        }
        this.pointer = {clientX:event.clientX, clientY:event.clientY}
        const cameraOnly = event.altKey || event.shiftKey || event.ctrlKey || event.metaKey
        const hit = !cameraOnly && !this.action && this.hit(event)
        const editing = !cameraOnly && (this.action || hit)
        orbit.mouseButtons.LEFT = editing ? null : THREE.MOUSE.ROTATE
        orbit.touches.ONE = editing ? null : THREE.TOUCH.ROTATE
        this.press = cameraOnly ? null : {id:event.pointerId, start:this.pointer, hit, moved:false}
        this.updateGhost()
    }
    pointerMove(event) {
        if (!event.isPrimary || this.committing) return
        this.pointer = {clientX:event.clientX, clientY:event.clientY}
        const press = this.press
        if (press?.id === event.pointerId && !press.moved &&
            Math.hypot(event.clientX - press.start.clientX, event.clientY - press.start.clientY) >= 5) {
            press.moved = true
            if (press.hit) {
                this.select(press.hit)
                this.setAction('move')
                const anchor = this.planePoint(press.start, this.elevation)
                if (anchor) this.dragOffset = this.movingVisual.position.clone().sub(anchor)
                press.dragging = true
            }
        }
        this.updateGhost()
    }
    pointerUp(event) {
        const press = this.press
        if (!press || press.id !== event.pointerId || event.button !== 0) return
        if (document.elementFromPoint(event.clientX,event.clientY) !== this.surface) {
            this.interruptGesture()
            return
        }
        this.pointerMove(event)
        this.press = null
        if (this.action) this.place()
        else if (!press.moved) this.select(press.hit)
    }
    async place() {
        if (this.committing) return
        const point = this.destination()
        if (!point) { this.status.textContent = '请点按地图中可见的地面。'; return }
        const position = point.toArray().map(v => Math.round(v * 100) / 100)
        if (this.action === 'move') {
            this.edit({position})
            return
        }
        const {signal} = this.placement
        this.committing = true
        this.status.textContent = '正在放置…'
        try {
            await this.previewAsset.ready
            signal.throwIfAborted()
            const item = await this.layout.add(this.models.get(this.catalog.value), position, signal)
            if (signal.aborted) return
            this.select(item.id)
            this.status.textContent = '已保存。可直接拖动模型调整位置。'
        } catch (error) {
            if (!signal.aborted) {
                this.setAction('')
                this.status.textContent = error.message
            }
        }
    }
}
