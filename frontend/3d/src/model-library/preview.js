import * as THREE from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { disposeBuildVisual, loadBuildVisual } from '../build/model.js'
import { modelSize, shapeNames } from './draft.js'

export function makePreview(container) {
    const message = container.querySelector('.view-message')
    let renderer
    let scene, camera, controls, object, grid, activeLoad
    const center = new THREE.Vector3()
    const direction = new THREE.Vector3(1.35, -1.75, 1.05).normalize()
    let radius = 1

    function draw() {
        if (container.clientWidth && container.clientHeight) renderer.render(scene, camera)
    }

    function resize() {
        const width = container.clientWidth, height = container.clientHeight
        if (!width || !height) return
        const aspect = width / height
        const half = radius * 1.18 / Math.min(aspect, 1)
        Object.assign(camera, { left: -half * aspect, right: half * aspect, top: half, bottom: -half })
        camera.updateProjectionMatrix()
        renderer.setSize(width, height, false)
        draw()
    }

    function init() {
        if (renderer) return
        renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true })
        renderer.setPixelRatio(Math.min(devicePixelRatio, 2))
        const canvas = renderer.domElement
        canvas.tabIndex = 0
        canvas.setAttribute('role', 'img')
        container.prepend(canvas)
        scene = new THREE.Scene()
        camera = new THREE.OrthographicCamera(-1, 1, 1, -1, .01, 1000)
        camera.up.set(0, 0, 1)
        const sky = new THREE.HemisphereLight(0xffffed, 0xbbc7aa, 2.3)
        sky.position.set(0, 0, 1)
        const sun = new THREE.DirectionalLight(0xfff5dc, 2.45)
        sun.position.set(-5, -7, 10)
        scene.add(sky, sun)
        controls = new OrbitControls(camera, canvas)
        controls.enablePan = false
        controls.minZoom = .45
        controls.maxZoom = 6
        controls.maxPolarAngle = Math.PI * .495
        controls.addEventListener('change', draw)
        new ResizeObserver(resize).observe(container)
        canvas.addEventListener('keydown', event => {
            if (!object || !['ArrowLeft', 'ArrowRight', '+', '-', '='].includes(event.key)) return
            event.preventDefault()
            if (event.key.startsWith('Arrow')) {
                const angle = event.key === 'ArrowLeft' ? -.2 : .2
                camera.position.sub(center).applyAxisAngle(camera.up, angle).add(center)
            } else {
                camera.zoom = THREE.MathUtils.clamp(camera.zoom * (event.key === '-' ? .85 : 1.18), .45, 6)
                camera.updateProjectionMatrix()
            }
            controls.update()
            draw()
        })
    }

    function reset() {
        if (!object) return
        camera.zoom = 1
        camera.position.copy(center).addScaledVector(direction, radius * 4)
        controls.target.copy(center)
        camera.near = radius * .01
        camera.far = radius * 100
        controls.update()
        resize()
    }

    function clear(text = '') {
        activeLoad?.abort()
        activeLoad = null
        for (const item of [object, grid]) {
            if (item) {
                scene.remove(item)
                disposeBuildVisual(item)
            }
        }
        object = grid = null
        message.textContent = text
        if (renderer) {
            renderer.domElement.hidden = true
            renderer.domElement.removeAttribute('aria-label')
        }
    }

    async function show(model) {
        clear('正在加载预览…')
        const controller = new AbortController()
        activeLoad = controller
        try {
            init()
            const loaded = await loadBuildVisual(model, controller.signal)
            if (controller.signal.aborted) {
                disposeBuildVisual(loaded)
                return
            }
            object = loaded
            scene.add(object)
            // Build visuals are centered in X/Y and grounded at Z=0. The catalog
            // measures only rendered vertices, including for indexed GLBs.
            center.set(0, 0, model.height / 2)
            radius = Math.max(Math.hypot(model.width, model.length, model.height) / 2, .1)
            grid = new THREE.GridHelper(radius * 3.3, 12, 0x9aaf96, 0xafbfaa)
            grid.rotation.x = Math.PI / 2
            grid.position.z = -radius * .006
            scene.add(grid)
            renderer.domElement.setAttribute('aria-label', [model.name || shapeNames[model.kind], modelSize(model), '三维预览，可拖动旋转、滚动缩放，也可使用左右方向键和加减键。'].filter(Boolean).join('，'))
            renderer.domElement.hidden = false
            message.textContent = ''
            reset()
        } catch {
            if (controller.signal.aborted) return
            clear('无法显示预览，请检查模型或浏览器的图形加速设置。')
            const retry = document.createElement('button')
            retry.type = 'button'
            retry.textContent = '重试预览'
            retry.onclick = () => show(model)
            message.append(retry)
        } finally {
            if (activeLoad === controller) activeLoad = null
        }
    }

    return { clear, show, reset }
}
