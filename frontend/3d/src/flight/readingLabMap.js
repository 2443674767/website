import * as THREE from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { DRACOLoader } from 'three/addons/loaders/DRACOLoader.js'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { disposeBuildVisual } from '../build/model.js'
import { blogNode as node, blogButton as button } from '../javascript/blogClient.js'

export async function showLabMap(content, url, signal) {
    const response = await fetch(url, {signal})
    if(!response.ok) throw new Error('无法读取地图')
    const bytes = await response.arrayBuffer()
    signal.throwIfAborted()
    const draco = new DRACOLoader().setDecoderPath('/draco/gltf/').setWorkerLimit(1)
    let model
    try { model = (await new GLTFLoader().setDRACOLoader(draco).parseAsync(bytes, '')).scene }
    finally { draco.dispose() }

    let renderer, controls, size
    const surface = node('div','flight-lab-map')
    const toolbar = node('div','flight-board-tools')
    function dispose() {
        size?.disconnect()
        controls?.dispose()
        disposeBuildVisual(model)
        renderer?.dispose()
        renderer?.forceContextLoss()
        surface.remove()
        toolbar.remove()
    }
    try {
        signal.throwIfAborted()
        renderer = new THREE.WebGLRenderer({antialias:true})
        renderer.setPixelRatio(Math.min(devicePixelRatio,2))
        const scene = new THREE.Scene()
        scene.background = new THREE.Color(0x20282f)
        scene.add(model, new THREE.AmbientLight(0xffffff,2))
        const bounds = new THREE.Box3().setFromObject(model)
        const center = bounds.getCenter(new THREE.Vector3())
        const radius = Math.max(bounds.getSize(new THREE.Vector3()).length()/2,1)
        const camera = new THREE.PerspectiveCamera(40,1,radius*.01,radius*100)
        camera.up.set(0,0,1)
        const canvas = renderer.domElement
        canvas.tabIndex = 0
        canvas.setAttribute('aria-label','实验室三维地图，可拖动旋转、双指平移与缩放')
        controls = new OrbitControls(camera,canvas)
        controls.maxPolarAngle = Math.PI * .49
        controls.minDistance = radius * .2
        controls.maxDistance = radius * 12
        const draw = () => renderer.render(scene,camera)
        controls.addEventListener('change', draw)
        function resize() {
            if(!surface.clientWidth || !surface.clientHeight) return
            camera.aspect = surface.clientWidth/surface.clientHeight
            camera.updateProjectionMatrix()
            renderer.setSize(surface.clientWidth,surface.clientHeight,false)
            draw()
        }
        function reset() {
            const distance = radius * 3.1 / Math.min(1,camera.aspect)
            camera.position.copy(center).addScaledVector(new THREE.Vector3(1,-1,1.6).normalize(),distance)
            controls.target.copy(center)
            controls.update()
            draw()
        }
        toolbar.append(button('重置视角',reset))
        if(surface.requestFullscreen) toolbar.append(button('全屏查看', () => surface.requestFullscreen().catch(() => {})))
        surface.append(canvas)
        content.append(toolbar,surface)
        resize()
        reset()
        size = new ResizeObserver(resize)
        size.observe(surface)
        signal.addEventListener('abort', dispose, {once:true})
    } catch(error) { dispose(); throw error }
}
