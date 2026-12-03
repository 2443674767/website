import { finish } from '../sceneInterface.js'
import * as THREE from 'three'

const defaultAzimuth = -0.72
const defaultElevation = 0.93
const aspect = 960 / 558
const fov = 38
const halfFov = Math.tan(THREE.MathUtils.degToRad(fov / 2))
const defaultBack = new THREE.Vector3(
    Math.cos(defaultElevation) * Math.cos(defaultAzimuth),
    Math.cos(defaultElevation) * Math.sin(defaultAzimuth),
    Math.sin(defaultElevation)
)
const defaultRight = new THREE.Vector3(0, 0, 1).cross(defaultBack).normalize()
const defaultUp = defaultBack.clone().cross(defaultRight)

export default class LabMapBoard
{
    constructor({ board, camera, renderer, resources, time, releaseDriving })
    {
        this.board = board
        this.camera = camera
        this.renderer = renderer
        this.resources = resources
        this.time = time
        this.releaseDriving = releaseDriving
        this.canvas = renderer.domElement
        this.controls = document.querySelector('.board-map-controls')
        this.status = this.controls.querySelector('[role="status"]')
        this.resetButton = this.controls.querySelector('[data-map-reset]')
        this.openButton = this.controls.querySelector('[data-map-fullscreen]')
        this.fullscreen = document.querySelector('.lab-map-fullscreen')
        this.fullscreenView = this.fullscreen.querySelector('.lab-map-screen')
        this.ray = new THREE.Raycaster()
        this.pointer = new THREE.Vector2()
        this.panAxis = new THREE.Vector3()
        this.drag = null
        this.active = false
        this.loading = false
        this.retryAt = 0
        this.resetButton.addEventListener('click', () => this.reset())
        this.openButton.addEventListener('click', () => this.openFullscreen())
        this.fullscreen.querySelector('[data-map-reset]').addEventListener('click', () => this.reset())
        this.fullscreen.querySelector('[data-map-close]').addEventListener('click', () => this.fullscreen.close())
        this.fullscreen.addEventListener('close', () => this.closeFullscreen())
        document.addEventListener('fullscreenchange', () =>
        {
            if(document.fullscreenElement === this.fullscreenView)
            {
                if(!this.fullscreen.open) this.exitNativeFullscreen()
                else this.nativeFullscreen = true
            }
            else if(this.nativeFullscreen)
            {
                this.nativeFullscreen = false
                if(this.fullscreen.open) this.fullscreen.close()
            }
        })
        for(const surface of [this.controls, this.fullscreen])
        {
            for(const event of ['mousedown', 'keydown', 'keyup'])
            {
                surface.addEventListener(event, input => input.stopPropagation())
            }
        }
        this.bindInput()
        time.on('tick', () => this.update(time.elapsed))
    }

    update(now)
    {
        const active = this.camera.boardView?.mesh === this.board.planeMesh
        if(active !== this.active)
        {
            this.active = active
            this.controls.hidden = !active
            this.canvas.classList.toggle('has-map-controls', active)
            if(!active && !this.fullscreen.open) this.endDrag()
        }
        if(!active || this.fullscreen.open) return

        if(!this.scene && !this.loading && now >= this.retryAt)
        {
            this.loading = true
            this.status.textContent = '正在加载实验室仿真地图…'
            this.resources.loadGroup('projectLabMap').then(() =>
            {
                this.setModel(this.resources.items.projectsLabMap.scene)
                this.status.textContent = '左键旋转 · 右键平移 · 滚轮缩放'
                this.resetButton.hidden = false
                this.openButton.hidden = false
            }).catch(error =>
            {
                this.retryAt = this.time.elapsed + 5000
                this.status.textContent = '地图加载中断，稍后重试'
                console.warn('实验室仿真地图加载失败', error)
            }).finally(() => { this.loading = false })
        }

        if(this.scene && this.dirty) this.render()
    }

    setModel(model)
    {
        // The published GLB already has corrected atlas UVs and uses Z as up.
        model.updateMatrixWorld(true)
        const bounds = new THREE.Box3().setFromObject(model)
        const size = bounds.getSize(new THREE.Vector3())
        this.homeCenter = bounds.getCenter(new THREE.Vector3())
        this.center = this.homeCenter.clone()
        this.fitCorners = []
        for(const x of [bounds.min.x, bounds.max.x])
        {
            for(const y of [bounds.min.y, bounds.max.y])
            {
                for(const z of [bounds.min.z, bounds.max.z])
                {
                    this.fitCorners.push(new THREE.Vector3(x, y, z).sub(this.homeCenter))
                }
            }
        }
        const materials = new Map()
        model.traverse(mesh =>
        {
            if(!mesh.isMesh) return
            const unlit = material =>
            {
                if(!materials.has(material))
                {
                    materials.set(material, new THREE.MeshBasicMaterial({
                        color: material.color,
                        map: material.map,
                        side: THREE.DoubleSide,
                        transparent: material.transparent,
                        opacity: material.opacity,
                        depthWrite: !material.transparent,
                        alphaTest: material.alphaTest,
                        vertexColors: material.vertexColors
                    }))
                }
                return materials.get(material)
            }
            mesh.material = Array.isArray(mesh.material) ? mesh.material.map(unlit) : unlit(mesh.material)
        })

        this.scene = new THREE.Scene()
        this.scene.background = new THREE.Color(finish.ink)
        this.scene.add(model)
        const grid = new THREE.GridHelper(Math.max(size.x, size.y) * 1.6, 24, finish.edge, finish.secondary)
        grid.rotation.x = Math.PI / 2
        grid.position.set(this.center.x, this.center.y, bounds.min.z - 0.12)
        this.scene.add(grid)

        this.mapCamera = new THREE.PerspectiveCamera(fov, aspect, 0.25, size.length() * 18)
        this.mapCamera.up.set(0, 0, 1)
        this.target = new THREE.WebGLRenderTarget(960, 558)
        this.target.texture.colorSpace = THREE.LinearSRGBColorSpace
        this.reset()
    }

    reset()
    {
        this.center.copy(this.homeCenter)
        this.azimuth = defaultAzimuth
        this.elevation = defaultElevation
        this.zoom = 1
        this.dirty = true
    }

    fitDistance(ratio)
    {
        // Fit the actual model corners at the initial oblique angle with a border on all sides.
        return Math.max(...this.fitCorners.map(corner => corner.dot(defaultBack) + Math.max(
            Math.abs(corner.dot(defaultRight)) / (halfFov * ratio * 0.88),
            Math.abs(corner.dot(defaultUp)) / (halfFov * 0.88)
        )))
    }

    updateCamera(ratio)
    {
        this.mapCamera.aspect = ratio
        this.mapCamera.updateProjectionMatrix()
        const radius = this.fitDistance(ratio) / this.zoom
        this.viewDistance = radius
        const flat = Math.cos(this.elevation) * radius
        this.mapCamera.position.set(
            this.center.x + flat * Math.cos(this.azimuth),
            this.center.y + flat * Math.sin(this.azimuth),
            this.center.z + Math.sin(this.elevation) * radius
        )
        this.mapCamera.lookAt(this.center)
        this.mapCamera.updateMatrixWorld()
    }

    render()
    {
        this.updateCamera(aspect)
        const previous = this.renderer.getRenderTarget()
        this.renderer.setRenderTarget(this.target)
        try
        {
            this.renderer.clear()
            this.renderer.render(this.scene, this.mapCamera)
        }
        finally
        {
            this.renderer.setRenderTarget(previous)
        }
        this.board.planeMesh.material.uniforms.uTexture.value = this.target.texture
        this.dirty = false
    }

    openFullscreen()
    {
        if(!this.active || !this.scene || this.fullscreen.open) return
        this.endDrag()
        this.releaseDriving()
        this.canvasParent = this.canvas.parentNode
        this.canvasSibling = this.canvas.nextSibling
        this.fullscreen.showModal()
        this.fullscreenView.prepend(this.canvas)
        this.dirty = true
        this.fullscreenView.requestFullscreen?.().catch(() => {})
    }

    exitNativeFullscreen()
    {
        if(document.fullscreenElement === this.fullscreenView) document.exitFullscreen().catch(() => {})
    }

    closeFullscreen()
    {
        this.endDrag()
        this.canvasParent.insertBefore(this.canvas, this.canvasSibling)
        this.exitNativeFullscreen()
        this.dirty = true
    }

    renderFullscreen()
    {
        if(!this.fullscreen.open) return false
        const { width, height } = this.canvas
        if(this.dirty || this.fullscreenWidth !== width || this.fullscreenHeight !== height)
        {
            this.fullscreenWidth = width
            this.fullscreenHeight = height
            this.updateCamera(width / height)
            this.renderer.setRenderTarget(null)
            this.renderer.clear()
            this.renderer.render(this.scene, this.mapCamera)
            this.dirty = false
        }
        return true
    }

    pan(dx, dy)
    {
        const height = this.canvas.clientHeight * (this.fullscreen.open ? 1 : 0.68)
        const worldPerPixel = 2 * this.viewDistance * halfFov / height
        this.center.addScaledVector(this.panAxis.setFromMatrixColumn(this.mapCamera.matrixWorld, 0), -dx * worldPerPixel)
        this.center.addScaledVector(this.panAxis.setFromMatrixColumn(this.mapCamera.matrixWorld, 1), dy * worldPerPixel)
    }

    hitsFrame(event)
    {
        if(!this.scene) return false
        if(this.fullscreen.open) return true
        if(!this.active) return false
        const rect = this.canvas.getBoundingClientRect()
        this.pointer.set(
            (event.clientX - rect.left) / rect.width * 2 - 1,
            1 - (event.clientY - rect.top) / rect.height * 2
        )
        this.ray.setFromCamera(this.pointer, this.camera.instance)
        return this.ray.intersectObject(this.board.planeMesh).length > 0
    }

    endDrag()
    {
        if(!this.drag) return
        const { id } = this.drag
        this.drag = null
        if(this.canvas.hasPointerCapture(id)) this.canvas.releasePointerCapture(id)
        this.canvas.classList.remove('is-dragging-map')
    }

    bindInput()
    {
        this.canvas.addEventListener('pointerdown', event =>
        {
            if(event.button > 2 || this.drag || !this.hitsFrame(event)) return
            event.preventDefault()
            event.stopImmediatePropagation()
            this.drag = { id: event.pointerId, x: event.clientX, y: event.clientY, pan: event.button !== 0 || event.shiftKey }
            this.canvas.setPointerCapture(event.pointerId)
            this.canvas.classList.add('is-dragging-map')
        }, true)

        this.canvas.addEventListener('pointermove', event =>
        {
            const drag = this.drag
            if(!drag || event.pointerId !== drag.id) return
            event.stopImmediatePropagation()
            const dx = event.clientX - drag.x
            const dy = event.clientY - drag.y
            if(drag.pan) this.pan(dx, dy)
            else
            {
                this.azimuth -= dx * 0.009
                this.elevation = THREE.MathUtils.clamp(this.elevation + dy * 0.007, 0.14, 1.51)
            }
            drag.x = event.clientX
            drag.y = event.clientY
            this.dirty = true
        }, true)

        for(const name of ['pointerup', 'pointercancel', 'lostpointercapture'])
        {
            this.canvas.addEventListener(name, event =>
            {
                if(this.drag?.id === event.pointerId) this.endDrag()
            }, true)
        }
        window.addEventListener('blur', () => this.endDrag())
        this.canvas.addEventListener('webglcontextrestored', () => { this.dirty = true })
        this.canvas.addEventListener('contextmenu', event =>
        {
            if(this.drag || this.hitsFrame(event)) event.preventDefault()
        })

        this.canvas.addEventListener('wheel', event =>
        {
            if(!this.hitsFrame(event)) return
            event.preventDefault()
            event.stopImmediatePropagation()
            const scale = event.deltaMode === 1 ? 18 : 1
            this.zoom = THREE.MathUtils.clamp(this.zoom * Math.exp(-event.deltaY * scale * 0.0015), 0.55, 2.8)
            this.dirty = true
        }, { capture: true, passive: false })
        // The driving camera still listens for the legacy wheel event.
        this.canvas.addEventListener('mousewheel', event =>
        {
            if(this.hitsFrame(event)) event.stopImmediatePropagation()
        }, true)
    }
}
