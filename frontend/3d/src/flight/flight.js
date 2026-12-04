import * as T from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { MeshoptDecoder } from 'three/addons/libs/meshopt_decoder.module.js'
import { createChunkLoader, createIslandStream, disposeObjects } from './islandStream.js'
import groups from '../javascript/resourceGroups.js'
import createModelResolver from '../javascript/modelUrls.js'
import { createFlightRoom } from './flight-room.js'
import { createFlightControls } from './controls.js'
import { flightDestinations } from './destinations.js'
import { FlightMotion } from './motion.js'
import { createSky } from './sky.js'
import { flightStartingScreen } from './startingScreen.js'
import './flight.css'

async function loadOverviewAndAircraft(resolve, loader, onProgress) {
    const names = groups.flight.map(asset => asset.name)
    const urls = await resolve(names)
    const progress = names.map(() => 0)
    const report = () => onProgress(.05 + (progress[0] + progress[1]) * .24)
    report()
    const assets = await Promise.allSettled(names.map(async (name, i) => {
        const gltf = await loader.loadAsync(urls[name], event => {
            if(!event.lengthComputable || !event.total) return
            progress[i] = Math.min(.96, event.loaded / event.total)
            report()
        })
        progress[i] = 1
        report()
        return gltf.scene
    }))
    const failure = assets.find(asset => asset.status === 'rejected')
    if(failure) {
        for(const asset of assets) if(asset.status === 'fulfilled') disposeObjects(asset.value)
        throw failure.reason
    }
    return assets.map(asset => asset.value)
}

export async function loadFlight({ canvas, map, onProgress = () => {}, onLoadingScreen = () => {} }) {
    const renderer = new T.WebGLRenderer({ canvas, antialias: true, powerPreference: 'high-performance' })
    renderer.setPixelRatio(Math.min(devicePixelRatio, matchMedia('(pointer:coarse)').matches ? 1.5 : 1.8))
    const gate = flightStartingScreen(renderer)
    onLoadingScreen()
    const resolver = createModelResolver(__MODEL_RELEASE_VERSION__, fetch, import.meta.env.DEV || location.hostname === 'www.zhangyuan.click')
    const loader = new GLTFLoader().setMeshoptDecoder(MeshoptDecoder)
    const scene = new T.Scene()
    let template, obstacles, motion, destinations
    try {
        const [islands, drone] = await loadOverviewAndAircraft(resolver, loader, value => {
            gate.progress(value)
            onProgress(value)
        })
        template = drone
        scene.add(islands)
        destinations = flightDestinations(islands)
        const spawn = islands.getObjectByName('Spawn_Player').getWorldPosition(new T.Vector3())
        motion = new FlightMotion(spawn)
        const saved = map.account && map.visit?.mapId === map.id && map.visit.position
        if(Array.isArray(saved) && saved.length === 3 && saved.every(Number.isFinite)) {
            motion.reset(new T.Vector3(saved[0], saved[2], saved[1]))
        }
        obstacles = createIslandStream(islands, createChunkLoader(resolver, loader))
        await obstacles.prepare(motion.position)
    } catch(error) {
        obstacles?.dispose()
        disposeObjects(scene)
        if(template) disposeObjects(template)
        gate.dispose()
        renderer.dispose()
        throw error
    }
    const backdrop = createSky(scene)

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
        const barrier = obstacles.rayIntersect(ray, origin.distanceTo(eye) + .25)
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
        obstacles.update(motion.position)
        freshView = true
        ascent = 0
    }
    function restorePose(pose) {
        if(pose?.position?.length !== 3 || !pose.position.every(Number.isFinite) ||
            pose?.quaternion?.length !== 4 || !pose.quaternion.every(Number.isFinite)) return
        const heading = restoredHeading.setFromQuaternion(new T.Quaternion().fromArray(pose.quaternion)).y
        motion.reset(new T.Vector3().fromArray(pose.position), heading)
        obstacles.update(motion.position)
        local.position.copy(motion.position)
        local.rotation.set(0, motion.heading, 0)
        ascent = 0
        freshView = true
    }
    function frame(time) {
        const dt = Math.min(.06, (time - lastTime) / 1000)
        lastTime = time
        const input = controls.read()
        obstacles.update(motion.position)
        const canMove = !controls.isVisiting() && obstacles.readyAt(motion.position, motion.body.radius - .001)
        if(canMove && ascent > 0) {
            if(input.lift !== 0) ascent = 0
            else {
                input.lift = Math.min(1, ascent * 2.4) * .55
                ascent -= dt
            }
        }
        if(canMove) motion.update(input, dt, obstacles)
        else motion.velocity.set(0, 0, 0)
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
        obstacles.dispose()
        disposeObjects(scene)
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
            controls = createFlightControls({map, reset, destinations, motion, getRoom: () => room, aircraft: local, getNickname: () => room?.nickname})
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
