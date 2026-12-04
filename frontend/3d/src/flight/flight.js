import * as T from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { DRACOLoader } from 'three/addons/loaders/DRACOLoader.js'
import { Octree } from 'three/addons/math/Octree.js'
import groups from '../javascript/resourceGroups.js'
import createModelResolver from '../javascript/modelUrls.js'
import { createFlightRoom } from './flight-room.js'
import { createFlightControls } from './controls.js'
import { flightDestinations } from './destinations.js'
import { FlightMotion } from './motion.js'
import { createSky } from './sky.js'
import { flightStartingScreen } from './startingScreen.js'
import './flight.css'

async function loadAircraftAndIslands(onProgress) {
    const names = groups.flight.map(asset => asset.name)
    const resolver = createModelResolver(__MODEL_RELEASE_VERSION__, fetch, import.meta.env.DEV || location.hostname === 'www.zhangyuan.click')
    const urls = await resolver(names)
    const draco = new DRACOLoader().setDecoderPath('/draco/gltf/').setWorkerLimit(2)
    const loader = new GLTFLoader().setDRACOLoader(draco)
    const progress = [0, 0]
    const report = () => onProgress(.05 + progress[0] * .61 + progress[1] * .17)
    try {
        report()
        return await Promise.all(names.map(async (name, index) => {
            const gltf = await loader.loadAsync(urls[name], event => {
                if(!event.lengthComputable || event.total <= 0) return
                progress[index] = Math.min(.96, event.loaded / event.total)
                report()
            })
            progress[index] = 1
            report()
            return gltf.scene
        }))
    } finally { draco.dispose() }
}

export async function loadFlight({ canvas, map, onProgress = () => {}, onLoadingScreen = () => {} }) {
    const renderer = new T.WebGLRenderer({ canvas, antialias: true, powerPreference: 'high-performance' })
    renderer.setPixelRatio(Math.min(devicePixelRatio, matchMedia('(pointer:coarse)').matches ? 1.5 : 1.8))
    const gate = flightStartingScreen(renderer)
    onLoadingScreen()
    let models
    try {
        models = await loadAircraftAndIslands(value => {
            gate.progress(value)
            onProgress(value)
        })
    } catch (error) {
        gate.dispose()
        renderer.dispose()
        throw error
    }
    const [islands, template] = models
    const scene = new T.Scene()
    scene.add(islands)
    const backdrop = createSky(scene)
    const obstacles = new Octree().fromGraphNode(islands)
    const destinations = flightDestinations(islands)
    const spawn = new T.Vector3(0, 5, 20)
    islands.getObjectByName('Spawn_Player')?.getWorldPosition(spawn)
    const motion = new FlightMotion(spawn)

    const aircraft = new Set()
    function createDrone() {
        const drone = template.clone(true)
        const rotors = ['Rotor_FL','Rotor_FR','Rotor_RL','Rotor_RR'].map(name => drone.getObjectByName(name))
        const entry = { drone, rotors, rest: rotors.map(rotor => rotor?.quaternion.clone()) }
        aircraft.add(entry)
        drone.userData.dispose = () => aircraft.delete(entry)
        return drone
    }
    const local = createDrone()
    scene.add(local)
    const camera = new T.PerspectiveCamera(55, 1, .10, 560)
    const up = new T.Vector3(0, 1, 0)
    const eye = new T.Vector3(), look = new T.Vector3(), origin = new T.Vector3(), ray = new T.Ray()
    const spin = new T.Quaternion(), restoredHeading = new T.Euler(0, 0, 0, 'YXZ')
    let viewWidth = 0, viewHeight = 0, viewHeading = 0, freshView = true
    let controls, room, lastTime = 0, rotorAngle = 0, lastHud = -Infinity, started = false, disposed = false
    let ascent = 0

    function draw(dt) {
        const width = Math.max(1, canvas.clientWidth), height = Math.max(1, canvas.clientHeight)
        if(width !== viewWidth || height !== viewHeight) {
            viewWidth = width
            viewHeight = height
            renderer.setSize(width, height, false)
            camera.aspect = width / height
            camera.updateProjectionMatrix()
        }
        local.position.copy(motion.position)
        // Drag tilts the fuselage while the view stays level with the horizon.
        const speedForward = -motion.velocity.x * Math.sin(motion.heading) - motion.velocity.z * Math.cos(motion.heading)
        local.rotation.set(-speedForward * .014, motion.heading, motion.yawSpeed * .13, 'YXZ')
        rotorAngle = (rotorAngle + dt * 60) % (Math.PI * 2)
        for(const {rotors, rest} of aircraft) {
            rotors.forEach((rotor, i) => {
                if(rotor) rotor.quaternion.copy(rest[i]).multiply(spin.setFromAxisAngle(up, (i === 0 || i === 3) ? rotorAngle : -rotorAngle))
            })
        }
        const follow = freshView ? 1 : 1 - Math.exp(-8 * dt)
        viewHeading += Math.atan2(Math.sin(motion.heading-viewHeading), Math.cos(motion.heading-viewHeading)) * follow
        origin.copy(local.position).y += .2
        const distance = Math.max(5.7, 4 / camera.aspect)
        eye.set(0, 2.45, distance).applyAxisAngle(up, viewHeading).add(origin)
        eye.lerpVectors(camera.position, eye, follow)
        ray.origin.copy(origin)
        ray.direction.subVectors(eye, origin).normalize()
        const barrier = obstacles.rayIntersect(ray)
        if(barrier && barrier.distance < origin.distanceTo(eye) + .25) {
            ray.at(Math.max(.18, barrier.distance - .25), eye)
        }
        camera.position.copy(eye)
        look.set(0, .68, -3.7).applyAxisAngle(up, viewHeading).add(origin)
        camera.lookAt(look)
        backdrop.position.copy(camera.position)
        renderer.render(scene, camera)
        freshView = false
    }
    function reset() {
        motion.reset()
        freshView = true
        ascent = 0
    }
    function restorePose(pose) {
        if(!pose?.position?.every(Number.isFinite) || !pose?.quaternion?.every(Number.isFinite)) return
        const heading = restoredHeading.setFromQuaternion(new T.Quaternion().fromArray(pose.quaternion)).y
        motion.reset(new T.Vector3().fromArray(pose.position), heading)
        local.position.copy(motion.position)
        local.rotation.set(0, motion.heading, 0)
        ascent = 0
        freshView = true
    }
    function frame(time) {
        const dt = Math.min(.06, (time - lastTime) / 1000)
        lastTime = time
        const input = controls.read()
        if(ascent > 0) {
            if(input.lift !== 0) ascent = 0
            else {
                input.lift = Math.min(1, ascent * 2.4) * .55
                ascent -= dt
            }
        }
        motion.update(input, dt, obstacles)
        draw(dt)
        room?.update(dt)
        if(time - lastHud >= 100) {
            controls.display()
            lastHud = time
        }
    }
    function dispose() {
        if(disposed) return
        disposed = true
        if (!started) gate.dispose()
        renderer.setAnimationLoop(null)
        window.removeEventListener('pagehide', onHide)
        room?.dispose()
        controls?.dispose()
        const materials = new Set(), geometries = new Set(), textures = new Set()
        scene.traverse(object => {
            if(object.geometry) geometries.add(object.geometry)
            if(object.material) for(const mat of [].concat(object.material)) materials.add(mat)
        })
        for(const mat of materials) {
            for(const value of Object.values(mat)) if(value?.isTexture) textures.add(value)
            mat.dispose()
        }
        for(const geometry of geometries) geometry.dispose()
        for(const texture of textures) texture.dispose()
        obstacles.clear()
        aircraft.clear()
        renderer.dispose()
    }
    function onHide(event) { if(!event.persisted) dispose() }
    window.addEventListener('pagehide', onHide)
    try {
        gate.ready()
        onProgress(1)
    } catch(error) { dispose(); throw error }
    return {
        start() {
            if(started || disposed) return
            started = true
            gate.dispose()
            draw(0)
            ascent = .85
            controls = createFlightControls({map, reset, destinations, motion, getNickname: () => room?.nickname})
            controls.display()
            room = createFlightRoom({ map, scene, createDrone, getPose: () => local, restorePose,
                account: map.account, visit: map.visit, voiceHost: controls.voiceHost,
                onAccessLost: () => { location.href = '/' } })
            lastTime = performance.now()
            renderer.setAnimationLoop(frame)
        },
        dispose
    }
}
