import { PerspectiveCamera, Scene, Vector2 } from 'three'
import { EffectComposer } from 'three/addons/postprocessing/EffectComposer.js'
import { RenderPass } from 'three/addons/postprocessing/RenderPass.js'
import { createGlowsPass } from '../javascript/Passes/Glows.js'
import Floor from '../javascript/World/Floor.js'
import { createFloorBorder } from '../javascript/World/Area.js'
import { startingLabels, revealStartLabel } from '../javascript/World/startingLabels.js'

// Render the driving map's original start graphics on the flight renderer until takeoff.
export function flightStartingScreen(renderer) {
    const scene = new Scene()
    const floor = new Floor({})
    const border = createFloorBorder(new Vector2(2.35, 1.5))
    scene.add(floor.container, border.mesh)
    const {loadingLabel, startLabel} = startingLabels(scene, '开始飞行')
    const camera = new PerspectiveCamera(40, 1, 1, 80)
    camera.up.set(0, 0, 1)
    camera.position.set(1.135, -1.45, 1.15).setLength(21.5)
    camera.lookAt(0, 0, 0)
    const composer = new EffectComposer(renderer)
    const glow = createGlowsPass()
    composer.addPass(new RenderPass(scene, camera))
    composer.addPass(glow)
    const size = new Vector2()
    const uniforms = border.material.uniforms
    uniforms.uAlpha.value = 1
    uniforms.uLoadProgress.value = 0

    function render() {
        const width = Math.max(1, renderer.domElement.clientWidth)
        const height = Math.max(1, renderer.domElement.clientHeight)
        renderer.getSize(size)
        if (size.x !== width || size.y !== height) {
            renderer.setSize(width, height, false)
            composer.setSize(width, height)
        }
        if (camera.aspect !== width / height) {
            camera.aspect = width / height
            camera.updateProjectionMatrix()
        }
        composer.render()
    }
    render()
    renderer.setAnimationLoop(render)
    return {
        progress(value) { uniforms.uLoadProgress.value = value },
        ready() {
            uniforms.uLoadProgress.value = 1
            loadingLabel.visible = false
            revealStartLabel(border, startLabel)
        },
        dispose() {
            renderer.setAnimationLoop(null)
            for (const object of [floor.mesh, border.mesh, loadingLabel, startLabel]) {
                if (!object.isSprite) object.geometry.dispose()
                object.material.map?.dispose()
                object.material.dispose()
            }
            floor.backgroundTexture.dispose()
            glow.dispose()
            composer.dispose()
        }
    }
}
