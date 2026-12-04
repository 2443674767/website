import * as THREE from 'three'
import { BuildLayout } from './layout.js'
import { fetchBuildCatalog } from './catalog.js'
import './map-build.css'

const fields = { position:'位置', rotation:'旋转', scale:'缩放' }
const ground = new THREE.Plane(new THREE.Vector3(0, 0, 1), 0)

export default class MapBuildMode {
    constructor(world) {
        this.world = world
        this.models = new Map()
        this.generation = 0
        this.ray = new THREE.Raycaster()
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
        this.surface.onclick = event => this.clickMap(event)
        this.world.renderer.domElement.after(this.surface)
        this.panel = document.createElement('section')
        this.panel.className = 'map-build-panel'
        this.panel.id = 'map-build-panel'
        this.panel.setAttribute('aria-labelledby', 'build-title')
        this.panel.hidden = true
        this.panel.innerHTML = `<header><h2 id="build-title">建造模式</h2><button type="button" data-close>完成搭建</button></header>
            <div class="build-content"><div class="build-label-row"><label for="build-model">仓库模型</label><a href="/model-library/">管理模型仓库 ↗</a></div>
            <div class="build-row"><select id="build-model"></select><button type="button" data-place>放置模型</button></div>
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
        this.catalog.onchange = () => this.setAction('')
        get('[data-delete]').onclick = () => {
            try { this.layout.remove(this.selected); this.select(''); this.status.textContent = '已删除实例。' }
            catch (error) { this.status.textContent = error.message }
        }
        get('[data-close]').onclick = () => this.close()
        this.panel.onkeydown = event => {
            event.stopPropagation()
            if (event.key === 'Escape') this.close()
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
        this.setAction('')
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
        this.action = action
        this.placeButton.textContent = action === 'add' ? '取消放置' : '放置模型'
        this.surface.classList.toggle('is-placing', Boolean(action))
        this.status.textContent = action ? '点按地图地面，确定放置位置。' : '点按已放置的模型可选中编辑。'
    }
    async clickMap(event) {
        if (this.busy) return
        const bounds = this.surface.getBoundingClientRect()
        const mouse = new THREE.Vector2((event.clientX - bounds.left) * 2 / bounds.width - 1, 1 - (event.clientY - bounds.top) * 2 / bounds.height)
        this.ray.setFromCamera(mouse, this.world.camera.instance)
        if (!this.action) {
            const visuals = Array.from(this.layout.objects.values(), entry => entry.visual)
            let node = this.ray.intersectObjects(visuals, true)[0]?.object
            while (node && !node.userData.buildId) node = node.parent
            this.select(node?.userData.buildId)
            return
        }
        const point = this.ray.ray.intersectPlane(ground, new THREE.Vector3())
        if (!point) { this.status.textContent = '请点按地图中可见的地面。'; return }
        const position = point.toArray().map(v => Math.round(v * 100) / 100)
        if (this.action === 'move') {
            position[2] = this.layout.items.get(this.selected).position[2]
            this.edit({position})
            return
        }
        this.busy = true
        this.status.textContent = '正在放置…'
        try {
            const item = await this.layout.add(this.models.get(this.catalog.value), position)
            this.select(item.id)
            this.status.textContent = '已放置，可以调整实例或完成搭建后试驾。'
        } catch (error) { this.status.textContent = error.message }
        finally { this.busy = false }
    }
}
