import * as THREE from 'three'
import { prepareLandmarkArrival, requestedLandmark } from '../javascript/World/LandmarkArrival.js'
import { CloudLayout, getDraftStorage, readDirectory, requestMap, selectMap } from './map-cloud.js'
import { MapDirectory } from './MapDirectory.js'
import { loadBuildVisual } from './model.js'
import { BuildLayout, fetchModel } from './layout.js'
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
        this.directory = new MapDirectory(this)
        this.initialize()
        this.refresh = () => {
            if (document.hidden || this.navigating) return
            if (this.map && !this.map.owned) this.refreshGuest()
            else if (!this.mapId) this.initialize()
            else if (this.cloud) this.cloud.flush()
        }
        window.addEventListener('online', this.refresh)
        window.addEventListener('pageshow', event => {
            if (event.persisted && this.navigating) location.reload()
        })
        document.addEventListener('visibilitychange', this.refresh)
        window.setInterval(this.refresh, 15000)
        world.time.on('tick', () => {
            this.layout.tick()
            if (this.outline) this.updateOutline()
        })
        window.addEventListener('hashchange', () => { if (location.hash === '#build') this.open() })
    }
    initialize() {
        if (this.initializing) return this.restore
        this.initializing = true
        this.restore = this.enter().catch(() => {
            this.entryMessage = '地图暂时无法读取，网络恢复后会自动重试。'
            this.directory.button.textContent = '地图 · 重试'
        }).finally(() => {
            this.initializing = false
            if (!this.navigating && location.hash === '#build' && this.cloud && this.panel.hidden) this.open()
        })
        return this.restore
    }
    async enter() {
        const [data, admin] = await Promise.all([readDirectory(), this.directory.readAdmin()])
        this.account = data.account
        this.entryMessage = ''
        let id = selectMap(new URL(location.href), {...data, admin})
        if (id === 'mine') id = (await requestMap('/mine', 'POST')).id
        this.pendingMapId = id
        let map
        try {
            if (id !== 'default' && !/^[0-9a-f]{32}$/.test(id)) throw Object.assign(new Error(), {status:404})
            map = await requestMap('/' + id)
        } catch (error) {
            if (id === 'default' || ![403, 404].includes(error.status)) throw error
            id = 'default'
            map = await requestMap('/default')
            this.entryMessage = '所选地图已关闭或无法访问，已进入默认地图。'
            const url = new URL(location.href)
            url.searchParams.set('map', id)
            history.replaceState(history.state, '', url)
        }
        this.pendingMapId = id
        this.nativeEditable = id === 'default' && admin
        if (id === 'default') map.owned = this.nativeEditable
        this.map = map
        this.directory.button.title = '正在载入地图布局'
        if (!map.owned || id === 'default') {
            this.layout.fetchModel = (modelId, signal) => fetchModel(modelId, signal, id)
            this.layout.loadVisual = (model, signal) => loadBuildVisual(model, signal, id)
        }
        let items = map.items
        let native = map.nativeTransforms || []
        if (map.owned) {
            const storage = getDraftStorage()
            const notify = (message, conflicts = []) => {
                this.syncStatus.textContent = message
                this.conflicts = conflicts
                this.conflictActions.hidden = !conflicts.length
            }
            this.cloud = this.nativeEditable ? this.directory.defaultLayout(storage, notify, map) : new CloudLayout(id, storage, notify)
            this.layout.persist = (before, after) => this.cloud.record(before, after)
            items = this.cloud.overlay(items)
            native = this.cloud.overlayNative(native)
            this.cloud.flush()
        }
        this.loadNative(native, map.changedNativeIds)
        if (location.hash === '#requirements') this.world.sections.blog.parkShelf()
        const landmark = id === 'default' ? requestedLandmark(new URL(location.href)) : null
        const [, arrival] = await Promise.all([
            this.layout.loadItems(items),
            landmark ? prepareLandmarkArrival(this.world, landmark) : null
        ])
        if (this.navigating) return
        if (location.hash === '#build' && map?.owned) {
            const url = new URL(location.href)
            url.searchParams.set('map', id)
            history.replaceState(history.state, '', url)
        }
        const visit = data.visit?.mapId === id && location.hash !== '#requirements' ? data.visit : null
        const choseMap = location.hash === '#drive'
        if (choseMap) history.replaceState(history.state, '', location.pathname + location.search)
        // A fresh account can claim its legacy parking before choosing a new place to drive.
        const deferParking = Boolean(data.legacy?.visit && !data.visit && !choseMap)
        this.world.mapVisits.accountId = this.account?.id
        await this.world.mapVisits.enter(id, visit, Boolean(this.account), deferParking, arrival)
        if (this.navigating) return
        this.world.sharedCars.switchMap(id)
        if (arrival) {
            // A guest's initial multiplayer frame normally assigns a spawn slot.
            // Queue the arrival until the socket has received that first frame.
            this.world.sharedCars.teleport()
            const url = new URL(location.href)
            url.searchParams.delete('landmark')
            history.replaceState(history.state, '', url)
            if (landmark === 'blog' || landmark === 'requirements')
                this.world.sections.blog.panel.open(landmark === 'blog' ? 'posts' : 'requirements')
        }
        this.mapId = id
        this.directory.button.textContent = id === 'default' ? '地图' : '地图 · ' + map.name
        this.directory.button.title = this.entryMessage || (map?.name ?? '默认地图')
        if (this.entryMessage || location.hash === '#maps' || (location.hash === '#build' && !this.cloud)) this.directory.open()
    }
    async refreshGuest() {
        if (this.checking) return
        this.checking = true
        try {
            const next = await requestMap('/' + (this.mapId || this.pendingMapId))
            // Initial restoration already owns the asset queue. Check room access
            // while it runs and reconcile placements once it has finished.
            if (!this.mapId || this.navigating) return
            this.loadNative(next.nativeTransforms, next.changedNativeIds)
            await this.layout.loadItems(next.items)
            this.map = next
            this.directory.button.textContent = '地图 · ' + next.name
        } catch (error) {
            if ([403, 404].includes(error.status)) await this.navigate('default')
        } finally { this.checking = false }
    }
    async navigate(id, edit = false, selected = false) {
        if (this.navigating) return
        this.navigating = true
        const url = new URL(location.href)
        url.searchParams.set('map', id)
        url.searchParams.delete('landmark')
        url.hash = edit ? 'build' : (selected && this.world.mapVisits.deferredMap ? 'drive' : 'enter')
        await this.cloud?.flush()
        await this.world.mapVisits.flush()
        if (this.mapId !== id) this.world.sharedCars.switchMap(null)
        if (url.pathname + url.search === location.pathname + location.search) {
            history.replaceState(history.state, '', url)
            location.reload()
        } else location.assign(url.href)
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
            <p data-status role="status"></p><small data-sync role="status">布局自动同步至云端</small>
            <div data-conflict class="build-row" hidden><button type="button" data-local>使用本机编辑</button><button type="button" data-cloud>使用云端编辑</button></div></div>`
        document.querySelector('main').append(this.panel)
        const get = selector => this.panel.querySelector(selector)
        this.syncStatus = get('[data-sync]')
        this.conflictActions = get('[data-conflict]')
        for (const [selector, useLocal] of [['[data-local]', true], ['[data-cloud]', false]]) {
            get(selector).onclick = async () => {
                await this.cloud.resolve(this.conflicts, useLocal)
                await this.navigate(this.mapId, true)
            }
        }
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
                    const item = this.selectedItem()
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
            if (this.nativeEntry) return this.resetNative()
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
        await this.restore
        if (!this.panel.hidden) return
        if (!this.cloud) {
            if (!this.account) {
                this.entryMessage = '登录后可创建并搭建自己的地图。'
                return this.directory.open()
            }
            try {
                const mine = await requestMap('/mine', 'POST')
                return this.navigate(mine.id, true)
            } catch {
                this.entryMessage = '无法打开我的地图，请检查网络后重试。'
                return this.directory.open()
            }
        }
        if (this.nativeEditable) {
            this.world.stream.requestRegions()
            this.world.nativeScenery.onAdd = () => {
                if (this.listFrame) return
                this.listFrame = requestAnimationFrame(() => { this.listFrame = null; this.renderInstances() })
            }
        }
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
            this.status.textContent = this.nativeEditable ? '点按原有场景模型可编辑位置，拖动模型可平移。' :
                (models.length ? '选择模型后，点按「放置模型」。' : '可前往模型仓库创建或上传模型。')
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
        this.world.nativeScenery.onAdd = null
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
    loadNative(transforms = [], changedIds = []) {
        this.world.nativeScenery.load(transforms)
        this.world.mapOverview.dirty = true
        this.world.stream.requestRegions(new Set(changedIds.map(id => id.split('-')[0])))
    }
    get nativeEntry() {
        return this.nativeEditable && this.world.nativeScenery.entries.get(this.selected)
    }
    selectedItem() {
        const native = this.nativeEntry
        return native ? {position:native.position.toArray(), rotation:[0,0,0], scale:[1,1,1], fixed:true} : this.layout.items.get(this.selected)
    }
    renderInstances() {
        const options = [new Option('选择地图中的实例', '')]
        for (const item of this.layout.items.values()) {
            const suffix = this.layout.errors.has(item.id) ? ' · 未载入' : ''
            options.push(new Option(`${options.length}. ${item.name}${suffix}`, item.id))
        }
        if (this.nativeEditable) {
            const native = document.createElement('optgroup')
            native.label = '原有场景模型'
            for (const entry of this.world.nativeScenery.entries.values())
                native.append(new Option(entry.name, entry.id))
            options.push(native)
        }
        this.instances.replaceChildren(...options)
        this.instances.value = this.selected || ''
    }
    select(id) {
        this.selected = this.layout.items.has(id) || (this.nativeEditable && this.world.nativeScenery.entries.has(id)) ? id : ''
        this.setAction('')
        this.renderInstances()
        const item = this.selectedItem()
        this.editor.hidden = !item
        if (item) {
            const native = this.nativeEntry
            const loaded = Boolean(native) || this.layout.objects.has(item.id)
            for (const [key, inputs] of Object.entries(this.inputs)) inputs.forEach((input,i) => {
                input.value = item[key][i]
                input.disabled = !loaded || (native && key !== 'position')
            })
            this.physics.value = item.fixed ? 'fixed' : 'dynamic'
            this.physics.closest('.build-row').hidden = Boolean(native)
            this.physics.disabled = !loaded || Boolean(native)
            this.panel.querySelector('[data-move]').disabled = !loaded
            this.panel.querySelector('[data-delete]').textContent = native ? '恢复原位' : '删除实例'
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
        if ((entry || this.nativeEntry) && !this.panel.hidden) {
            this.outline = new THREE.Box3Helper(new THREE.Box3(), 0x1767af)
            this.updateOutline()
            this.container.add(this.outline)
        }
    }
    updateOutline() {
        const roots = this.nativeEntry?.visuals || [this.layout.objects.get(this.selected)?.visual]
        this.outline.box.makeEmpty()
        for (const root of roots) if (root) this.outline.box.expandByObject(root)
    }
    async resetNative() {
        const id = this.selected
        try {
            const scenery = this.world.nativeScenery
            const before = scenery.overrides.get(id)
            if (before) {
                this.cloud.recordNative(before, null)
                scenery.overrides.delete(id)
                scenery.apply(scenery.entries.get(id))
                this.select(id)
                if (!await this.cloud.flush()) return
                // The server fills a removed override with the published factory pose.
                const latest = await requestMap('/default')
                if (latest.generation !== this.map.generation || this.navigating) return
                this.loadNative(this.cloud.overlayNative(latest.nativeTransforms), latest.changedNativeIds)
            }
            this.select(this.selected)
            this.status.textContent = '已恢复原位。'
        } catch (error) { this.status.textContent = error.message }
    }
    edit(patch) {
        try {
            if (this.nativeEntry) {
                this.world.nativeScenery.edit(this.selected, patch.position, (before, after) => this.cloud.recordNative(before, after))
                this.world.mapOverview.dirty = true
            } else this.layout.edit(this.selected, patch)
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
        for (const [visual, visible] of this.hiddenVisuals || []) visual.visible = visible
        this.hiddenVisuals = []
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
            const native = this.nativeEntry
            const roots = native ? native.visuals : [entry.visual]
            this.movingVisual = native ? (native.objects.length === 1 && native.objects[0].collision.body.mass ? native.visuals[0] : native) : entry.visual
            this.elevation = this.movingVisual.position.z
            this.showGhost(native ? this.world.nativeScenery.preview(native, this.movingVisual.position) : entry.visual, Boolean(native))
            for (const root of roots) {
                this.hiddenVisuals.push([root, root.visible])
                root.visible = false
            }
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
    showGhost(source, native = false) {
        this.ghost = native ? source : source.clone(true)
        if (this.action === 'move' && !native) {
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
        if (this.nativeEditable)
            for (const entry of this.world.nativeScenery.entries.values()) visuals.push(...entry.visuals.filter(root => root.visible))
        const hit = this.ray.intersectObjects(visuals, true).find(({object}) => {
            if (object.userData.floorShadow) return false
            for (let node = object; node; node = node.parent) if (!node.visible) return false
            return true
        })
        let node = hit?.object
        while (node && !node.userData.buildId && !node.userData.nativeId) node = node.parent
        return node?.userData.buildId || node?.userData.nativeId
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
