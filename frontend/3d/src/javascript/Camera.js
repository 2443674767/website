import * as THREE from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import gsap from 'gsap'

export default class Camera
{
    constructor(_options)
    {
        // Options
        this.time = _options.time
        this.sizes = _options.sizes
        this.renderer = _options.renderer
        this.debug = _options.debug
        this.config = _options.config

        // Set up
        this.container = new THREE.Object3D()
        this.container.matrixAutoUpdate = false

        this.target = new THREE.Vector3(0, 0, 0)
        this.targetEased = new THREE.Vector3(0, 0, 0)
        this.mode = 'map'
        this.focus = new THREE.Vector3()
        this.freeEye = new THREE.Vector3()
        this.carHeading = 0
        this.carHeight = 0
        this.chaseHeading = 0
        this.easing = 0.15
        this.boardView = null
        this.introFocus = null

        // Debug
        if(this.debug)
        {
            this.debugFolder = this.debug.addFolder('camera')
            // this.debugFolder.open()
        }

        this.setAngle()
        this.setInstance()
        this.setZoom()
        this.setPan()
        this.setOrbitControls()
    }

    setMode(mode)
    {
        if(mode === this.mode) return
        if(this.mode === 'free') this.targetEased.copy(this.target)
        this.mode = mode
        this.pan.up()
        this.pan.reset()
        this.orbitControls.enabled = mode === 'free'
        if(mode === 'free')
        {
            this.orbitControls.target.copy(this.focus)
            this.orbitControls.update()
        }
        if(mode === 'chase') this.chaseHeading = this.carHeading
    }

    enterBuildView(surface)
    {
        this.drivingEye = this.instance.position.clone()
        this.drivingOrientation = this.instance.quaternion.clone()
        const target = this.mode === 'free' ? this.orbitControls.target.clone() : this.focus.clone()
        const orbit = new OrbitControls(this.instance, surface)
        orbit.target.copy(target)
        orbit.minDistance = 2
        orbit.maxDistance = 65
        orbit.maxPolarAngle = Math.PI * .48
        orbit.screenSpacePanning = false
        orbit.update()
        this.buildOrbit = orbit
    }

    leaveBuildView()
    {
        this.buildOrbit.dispose()
        this.buildOrbit = null
        this.instance.position.copy(this.drivingEye)
        this.instance.quaternion.copy(this.drivingOrientation)
        this.instance.updateMatrixWorld()
    }

    setAngle()
    {
        // Set up
        this.angle = {}

        // Items
        this.angle.items = {
            default: new THREE.Vector3(1.135, - 1.45, 1.15),
            projects: new THREE.Vector3(0.38, - 1.4, 1.63)
        }

        // Value
        this.angle.value = new THREE.Vector3()
        this.angle.value.copy(this.angle.items.default)

        // Set method
        this.angle.set = (_name) =>
        {
            const angle = this.angle.items[_name]
            if(typeof angle !== 'undefined')
            {
                gsap.to(this.angle.value, { ...angle, duration: 2, ease: 'power1.inOut' })
            }
        }

        // Debug
        if(this.debug)
        {
            this.debugFolder.add(this, 'easing').step(0.0001).min(0).max(1).name('easing')
            this.debugFolder.add(this.angle.value, 'x').step(0.001).min(- 2).max(2).name('invertDirectionX').listen()
            this.debugFolder.add(this.angle.value, 'y').step(0.001).min(- 2).max(2).name('invertDirectionY').listen()
            this.debugFolder.add(this.angle.value, 'z').step(0.001).min(- 2).max(2).name('invertDirectionZ').listen()
        }
    }

    setInstance()
    {
        // Set up
        this.instance = new THREE.PerspectiveCamera(40, this.sizes.viewport.width / this.sizes.viewport.height, 1, 80)
        this.instance.up.set(0, 0, 1)
        this.instance.position.copy(this.angle.value)
        this.instance.lookAt(new THREE.Vector3())
        this.container.add(this.instance)

        // Resize event
        this.sizes.on('resize', () =>
        {
            this.instance.aspect = this.sizes.viewport.width / this.sizes.viewport.height
            this.instance.updateProjectionMatrix()
        })

        const aim = new THREE.Vector3()
        const eye = new THREE.Vector3()
        const boardAim = new THREE.Vector3()
        const boardEye = new THREE.Vector3()
        const nextEye = new THREE.Vector3()
        let weight = 0

        // Time tick
        this.time.on('tick', () =>
        {
            if(this.buildOrbit) return
            // Reading a book temporarily frames its stage, including in free view.
            if(this.mode === 'free')
            {
                if(this.bookshopView && this.orbitControls.enabled)
                {
                    this.freeEye.copy(this.instance.position)
                    this.orbitControls.enabled = false
                }
                else if(!this.bookshopView && !this.orbitControls.enabled)
                {
                    this.instance.position.copy(this.freeEye)
                    this.orbitControls.enabled = true
                    this.orbitControls.update()
                    weight = 0
                }
            }
            if(!this.orbitControls.enabled)
            {
                this.targetEased.x += (this.target.x - this.targetEased.x) * this.easing
                this.targetEased.y += (this.target.y - this.targetEased.y) * this.easing
                this.targetEased.z += (this.target.z - this.targetEased.z) * this.easing

                aim.copy(this.targetEased)
                let distance = this.zoom.distance
                if(this.mode === 'map' && this.introFocus)
                {
                    // Frame the opening letters with the car, then return to regular car follow.
                    const fromSpawn = Math.hypot(this.targetEased.x, this.targetEased.y)
                    const framing = 1 - THREE.MathUtils.smoothstep(fromSpawn, 1.5, 7)
                    const portrait = 1 - THREE.MathUtils.smoothstep(this.instance.aspect, 0.55, 0.95)
                    aim.lerp(this.introFocus, framing * (0.27 + portrait * 0.58))
                    const fitDistance = Math.min(21.2 / this.instance.aspect, 56)
                    distance += framing * Math.max(0, fitDistance - distance)
                }
                if(this.mode === 'map' && this.crossroadsFocus)
                {
                    // Open up the view at the junction so portrait drivers can see the exits together.
                    const portrait = 1 - THREE.MathUtils.smoothstep(this.instance.aspect, .65, 1.15)
                    const atJunction = 1 - THREE.MathUtils.smoothstep(this.crossroadsFocus.distanceTo(this.targetEased), 3, 12)
                    const fitDistance = Math.min(29 / this.instance.aspect, 65) * (.85 + .3 * this.zoom.value)
                    const framing = portrait * atJunction
                    distance += framing * Math.max(0, fitDistance - distance)
                    aim.x = THREE.MathUtils.lerp(aim.x, this.crossroadsFocus.x, framing)
                    aim.y = THREE.MathUtils.lerp(aim.y, this.crossroadsFocus.y, framing)
                }
                eye.copy(this.angle.value).normalize().multiplyScalar(distance).add(aim)
                const blend = 1 - Math.exp(-this.time.delta / 170)
                if(this.mode === 'chase')
                {
                    const turn = this.carHeading - this.chaseHeading
                    this.chaseHeading += Math.atan2(Math.sin(turn), Math.cos(turn)) * blend
                    const dx = Math.cos(this.chaseHeading)
                    const dy = Math.sin(this.chaseHeading)
                    const behind = distance * 0.48
                    aim.z = this.carHeight + 0.8
                    eye.set(aim.x - dx * behind, aim.y - dy * behind, aim.z + behind * 0.55)
                    aim.x += dx * 1.8
                    aim.y += dy * 1.8
                }
                const board = this.bookshopView || (this.mode === 'map' && this.boardView)
                if(board)
                {
                    const halfFov = Math.tan(THREE.MathUtils.degToRad(this.instance.fov / 2))
                    // Fit the complete image in portrait and leave room for the header in landscape.
                    const distance = board.distance ?? Math.max(
                        board.width / (2 * halfFov * this.instance.aspect * 0.88),
                        board.height / (2 * halfFov * 0.68)
                    ) * (0.85 + 0.3 * this.zoom.value)
                    nextEye.copy(board.center).addScaledVector(board.normal, distance)
                    const follow = this.bookshopView || weight < 0.001 ? 1 : blend
                    boardAim.lerp(board.center, follow)
                    boardEye.lerp(nextEye, follow)
                }
                weight = this.bookshopView ? 1 : THREE.MathUtils.lerp(weight, board ? 1 : 0, blend)
                aim.lerp(boardAim, weight)
                this.instance.position.copy(eye).lerp(boardEye, weight)
                this.instance.lookAt(aim)
                this.focus.copy(aim)
                if(this.mode === 'map')
                {
                    this.instance.position.x += this.pan.value.x * (1 - weight)
                    this.instance.position.y += this.pan.value.y * (1 - weight)
                }
            }
        })
    }

    setZoom()
    {
        // Set up
        this.zoom = {}
        this.zoom.easing = 0.1
        this.zoom.minDistance = 14
        this.zoom.amplitude = 15
        this.zoom.value = this.config.cyberTruck ? 0.3 : 0.5
        this.zoom.targetValue = this.zoom.value
        this.zoom.distance = this.zoom.minDistance + this.zoom.amplitude * this.zoom.value

        // Listen to mousewheel event
        this.renderer.domElement.addEventListener('wheel', (_event) =>
        {
            if(this.mode === 'free') return
            this.zoom.targetValue += _event.deltaY * 0.001
            this.zoom.targetValue = Math.min(Math.max(this.zoom.targetValue, 0), 1)
        }, { passive: true })

        // Touch
        this.zoom.touch = {}
        this.zoom.touch.startDistance = 0
        this.zoom.touch.startValue = 0

        this.renderer.domElement.addEventListener('touchstart', (_event) =>
        {
            if(this.mode !== 'free' && _event.touches.length === 2)
            {
                this.zoom.touch.startDistance = Math.hypot(_event.touches[0].clientX - _event.touches[1].clientX, _event.touches[0].clientY - _event.touches[1].clientY)
                this.zoom.touch.startValue = this.zoom.targetValue
            }
        })

        this.renderer.domElement.addEventListener('touchmove', (_event) =>
        {
            if(this.mode !== 'free' && _event.touches.length === 2)
            {
                _event.preventDefault()

                const distance = Math.hypot(_event.touches[0].clientX - _event.touches[1].clientX, _event.touches[0].clientY - _event.touches[1].clientY)
                if(this.zoom.touch.startDistance < 1) return
                const ratio = distance / this.zoom.touch.startDistance

                this.zoom.targetValue = this.zoom.touch.startValue - (ratio - 1)
                this.zoom.targetValue = Math.min(Math.max(this.zoom.targetValue, 0), 1)
            }
        })

        // Time tick event
        this.time.on('tick', () =>
        {
            this.zoom.value += (this.zoom.targetValue - this.zoom.value) * this.zoom.easing
            this.zoom.distance = this.zoom.minDistance + this.zoom.amplitude * this.zoom.value
        })
    }

    setPan()
    {
        // Set up
        this.pan = {}
        this.pan.enabled = false
        this.pan.active = false
        this.pan.easing = 0.1
        this.pan.start = {}
        this.pan.start.x = 0
        this.pan.start.y = 0
        this.pan.value = {}
        this.pan.value.x = 0
        this.pan.value.y = 0
        this.pan.targetValue = {}
        this.pan.targetValue.x = this.pan.value.x
        this.pan.targetValue.y = this.pan.value.y
        this.pan.raycaster = new THREE.Raycaster()
        this.pan.mouse = new THREE.Vector2()
        this.pan.needsUpdate = false
        this.pan.hitMesh = new THREE.Mesh(
            new THREE.PlaneGeometry(500, 500, 1, 1),
            new THREE.MeshBasicMaterial({ color: 0xff0000, wireframe: true, visible: false })
        )
        this.container.add(this.pan.hitMesh)

        this.pan.reset = () =>
        {
            this.pan.targetValue.x = 0
            this.pan.targetValue.y = 0
        }

        this.pan.enable = () =>
        {
            this.pan.enabled = true

            // Update cursor
            this.renderer.domElement.classList.add('has-cursor-grab')
        }

        this.pan.disable = () =>
        {
            this.pan.enabled = false

            // Update cursor
            this.renderer.domElement.classList.remove('has-cursor-grab')
        }

        this.pan.down = (_x, _y) =>
        {
            if(this.mode !== 'map' || !this.pan.enabled)
            {
                return
            }

            // Update cursor
            this.renderer.domElement.classList.add('has-cursor-grabbing')

            // Activate
            this.pan.active = true

            // Update mouse position
            this.pan.mouse.x = (_x / this.sizes.viewport.width) * 2 - 1
            this.pan.mouse.y = - (_y / this.sizes.viewport.height) * 2 + 1

            // Get start position
            this.pan.raycaster.setFromCamera(this.pan.mouse, this.instance)

            const intersects = this.pan.raycaster.intersectObjects([this.pan.hitMesh])

            if(intersects.length)
            {
                this.pan.start.x = intersects[0].point.x
                this.pan.start.y = intersects[0].point.y
            }
        }

        this.pan.move = (_x, _y) =>
        {
            if(this.mode !== 'map' || !this.pan.enabled)
            {
                return
            }

            if(!this.pan.active)
            {
                return
            }

            this.pan.mouse.x = (_x / this.sizes.viewport.width) * 2 - 1
            this.pan.mouse.y = - (_y / this.sizes.viewport.height) * 2 + 1

            this.pan.needsUpdate = true
        }

        this.pan.up = () =>
        {
            // Deactivate
            this.pan.active = false

            // Update cursor
            this.renderer.domElement.classList.remove('has-cursor-grabbing')
        }

        // Mouse
        this.renderer.domElement.addEventListener('mousedown', (_event) =>
        {
            this.pan.down(_event.clientX, _event.clientY)
        })

        window.addEventListener('mousemove', (_event) =>
        {
            this.pan.move(_event.clientX, _event.clientY)
        })

        window.addEventListener('mouseup', () =>
        {
            this.pan.up()
        })

        // Touch
        this.renderer.domElement.addEventListener('touchstart', (_event) =>
        {
            if(_event.touches.length === 1)
            {
                this.pan.down(_event.touches[0].clientX, _event.touches[0].clientY)
            }
        })

        this.renderer.domElement.addEventListener('touchmove', (_event) =>
        {
            if(_event.touches.length === 1)
            {
                this.pan.move(_event.touches[0].clientX, _event.touches[0].clientY)
            }
        })

        this.renderer.domElement.addEventListener('touchend', () =>
        {
            this.pan.up()
        })

        // Time tick event
        this.time.on('tick', () =>
        {
            // If active
            if(this.pan.active && this.pan.needsUpdate)
            {
                // Update target value
                this.pan.raycaster.setFromCamera(this.pan.mouse, this.instance)

                const intersects = this.pan.raycaster.intersectObjects([this.pan.hitMesh])

                if(intersects.length)
                {
                    this.pan.targetValue.x = - (intersects[0].point.x - this.pan.start.x)
                    this.pan.targetValue.y = - (intersects[0].point.y - this.pan.start.y)
                }

                // Update needsUpdate
                this.pan.needsUpdate = false
            }

            // Update value and apply easing
            this.pan.value.x += (this.pan.targetValue.x - this.pan.value.x) * this.pan.easing
            this.pan.value.y += (this.pan.targetValue.y - this.pan.value.y) * this.pan.easing
        })
    }

    setOrbitControls()
    {
        // Set up
        this.orbitControls = new OrbitControls(this.instance, this.renderer.domElement)
        this.orbitControls.enabled = false
        this.orbitControls.minDistance = 2
        this.orbitControls.maxDistance = 55
        this.orbitControls.maxPolarAngle = Math.PI * 0.49
        this.orbitControls.screenSpacePanning = false
        this.orbitControls.zoomSpeed = 0.5

        // Debug
        if(this.debug)
        {
            this.debugFolder.add(this.orbitControls, 'enabled').name('orbitControlsEnabled')
        }
    }
}
