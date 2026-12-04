import '../../style/stream.css'
import { openMountainRace } from '../raceOverlay.js'
import * as THREE from 'three'
import Materials from './Materials.js'
import Floor from './Floor.js'
import Shadows from './Shadows.js'
import Physics from './Physics.js'
import Zones from './Zones.js'
import Objects from './Objects.js'
import Car from './Car.js'
import SharedCars from './SharedCars.js'
import MapVisits from './MapVisits.js'
import MapNickname from './MapNickname.js'
import MapVoice from './MapVoice.js'
import MapChat from './MapChat.js'
import MountainClub from './MountainClub.js'
import MapOverview from './MapOverview.js'
import MapBuildMode from '../../build/MapBuildMode.js'
import { places } from './MapLayout.js'
import '../../style/map-overview.css'
import '../../style/map-chat.css'
import Areas from './Areas.js'
import Tiles from './Tiles.js'
import RoadSigns from './RoadSigns.js'
import Walls from './Walls.js'
import IntroSection from './Sections/IntroSection.js'
import ProjectsSection from './Sections/ProjectsSection.js'
import CrossroadsSection from './Sections/CrossroadsSection.js'
import InformationSection from './Sections/InformationSection.js'
import PlaygroundSection from './Sections/PlaygroundSection.js'
import RequirementShelf from './Sections/RequirementShelf.js'
import BlogSection from './Sections/BlogSection.js'
import ArcadeSection from './Sections/ArcadeSection.js'
import ChatSection from './Sections/ChatSection.js'
// import DistinctionASection from './Sections/DistinctionASection.js'
// import DistinctionBSection from './Sections/DistinctionBSection.js'
// import DistinctionCSection from './Sections/DistinctionCSection.js'
// import DistinctionDSection from './Sections/DistinctionDSection.js'
import Controls from './Controls.js'
import Sounds from './Sounds.js'
import gsap from 'gsap'
import EasterEggs from './EasterEggs.js'
import { NativeScenery } from '../../build/native-scenery.js'
import { registerScenery, sceneSnapshot } from './registerScenery.js'
import SectionStream from './SectionStream.js'

export default class World
{
    constructor(_options)
    {
        // Options
        this.config = _options.config
        this.debug = _options.debug
        this.resources = _options.resources
        this.time = _options.time
        this.sizes = _options.sizes
        this.camera = _options.camera
        this.scene = _options.scene
        this.renderer = _options.renderer
        this.passes = _options.passes

        // Debug
        if(this.debug)
        {
            this.debugFolder = this.debug.addFolder('world')
            this.debugFolder.open()
        }

        // Set up
        this.container = new THREE.Object3D()
        this.container.matrixAutoUpdate = false

        // this.setAxes()
        this.setSounds()// 声音
        this.setControls()// 控制
        this.setFloor()// 地板设置
        this.setAreas()// 区域
        this.setStartingScreen()// 首屏动画（loading > start）
    }

    start()
    {
        window.setTimeout(() =>
        {
            this.camera.pan.enable()
        }, 2000)

        this.sounds.start()
        this.setReveal()
        this.setMaterials()
        this.setShadows()
        this.setPhysics()
        this.setZones()
        this.setObjects()
        this.setCar()// 汽车加载
        this.areas.car = this.car
        this.setTiles()
        this.setWalls()
        this.setEasterEggs()
        this.sharedCars = new SharedCars(this)
        this.mapVisits = new MapVisits(this)
        this.mapChat = new MapChat({
            send: (payload, assistant) => this.sharedCars.sendMessage(payload, assistant),
            loadPrivateHistory: signal => this.sharedCars.privateDialogue(undefined, signal),
            ask: payload => this.sharedCars.privateDialogue(payload),
            onSticker: (message, image, remaining) => this.sharedCars.stickers.show(message, image, remaining),
            releaseDriving: () => this.controls.releaseActions()
        })
        this.mapVoice = new MapVoice(this)
        this.mapNickname = new MapNickname(this)
        this.setSections()
        this.mapOverview = new MapOverview(this, openMountainRace)
        this.mountainClub = new MountainClub(this)
        this.buildMode = new MapBuildMode(this)
    }

    setReveal()
    {
        this.reveal = {}
        this.reveal.matcapsProgress = 0
        this.reveal.floorShadowsProgress = 0
        this.reveal.previousMatcapsProgress = null
        this.reveal.previousFloorShadowsProgress = null

        // Go method
        this.reveal.go = () =>
        {
            gsap.fromTo(this.reveal, { matcapsProgress: 0 }, { matcapsProgress: 1, duration: 3 })
            gsap.fromTo(this.reveal, { floorShadowsProgress: 0 }, { floorShadowsProgress: 1, duration: 3, delay: 0.5 })
            gsap.fromTo(this.shadows, { alpha: 0 }, { alpha: 0.5, duration: 3, delay: 0.5 })

            if(this.sections.intro)
            {
                gsap.fromTo(this.sections.intro.instructions.arrows.label.material, { opacity: 0 }, { opacity: 1, duration: 0.3, delay: 0.5 })
                if(this.sections.intro.otherInstructions)
                {
                    gsap.fromTo(this.sections.intro.otherInstructions.label.material, { opacity: 0 }, { opacity: 1, duration: 0.3, delay: 0.75 })
                }
            }

            // Car
            this.physics.car.chassis.body.sleep()
            // A shelf deep link has already parked the car in its interaction area.
            if(location.hash !== '#requirements' && !this.mapVisits.restoredPose) this.physics.car.chassis.body.position.set(0, 0, 12)
            this.sharedCars.join()

            window.setTimeout(() =>
            {
                this.physics.car.chassis.body.wakeUp()
            }, 300)

            // Sound
            gsap.fromTo(this.sounds.engine.volume, { master: 0 }, { master: 0.7, duration: 0.5, delay: 0.3, ease: 'power2.in' })
            window.setTimeout(() =>
            {
                this.sounds.play('reveal')
            }, 400)

            // Controls
            if(this.controls.touch)
            {
                window.setTimeout(() =>
                {
                    this.controls.touch.reveal()
                }, 400)
            }
        }

        // Time tick
        this.time.on('tick',() =>
        {
            // Matcap progress changed
            if(this.reveal.matcapsProgress !== this.reveal.previousMatcapsProgress)
            {
                // Update each material
                for(const _materialKey in this.materials.shades.items)
                {
                    const material = this.materials.shades.items[_materialKey]
                    material.uniforms.uRevealProgress.value = this.reveal.matcapsProgress
                }

                // Save
                this.reveal.previousMatcapsProgress = this.reveal.matcapsProgress
            }

            // Matcap progress changed
            if(this.reveal.floorShadowsProgress !== this.reveal.previousFloorShadowsProgress)
            {
                // Update each floor shadow
                this.materials.items.floorShadow.uniforms.uAlpha.value = this.reveal.floorShadowsProgress
                for(const _mesh of this.objects.floorShadows)
                {
                    _mesh.material.uniforms.uAlpha.value = this.reveal.floorShadowsProgress
                }

                // Save
                this.reveal.previousFloorShadowsProgress = this.reveal.floorShadowsProgress
            }
        })

        // Debug
        if(this.debug)
        {
            this.debugFolder.add(this.reveal, 'matcapsProgress').step(0.0001).min(0).max(1).name('matcapsProgress')
            this.debugFolder.add(this.reveal, 'floorShadowsProgress').step(0.0001).min(0).max(1).name('floorShadowsProgress')
            this.debugFolder.add(this.reveal, 'go').name('reveal')
        }
    }

    setStartingScreen()
    {
        this.startingScreen = {}
        let ready
        this.startingScreen.ready = new Promise(resolve => { ready = resolve })
        this.streamStatus = document.createElement('div')
        this.streamStatus.className = 'stream-status'
        this.streamStatus.setAttribute('role', 'status')
        document.body.append(this.streamStatus)

        // Area
        this.startingScreen.area = this.areas.add({
            position: new THREE.Vector2(0, 0),
            halfExtents: new THREE.Vector2(2.35, 1.5),
            hasKey: false,
            testCar: false,
            active: false
        })

        const makeLabel = (text, ready) =>
        {
            const canvas = document.createElement('canvas')
            canvas.width = 640
            canvas.height = 180
            const ctx = canvas.getContext('2d')
            ctx.fillStyle = ready ? '#005fc7' : '#eaf1f8'
            ctx.beginPath()
            ctx.roundRect(6, 6, 628, 168, 84)
            ctx.fill()
            ctx.font = '600 68px -apple-system, BlinkMacSystemFont, "PingFang SC", system-ui, sans-serif'
            ctx.textAlign = 'center'
            ctx.textBaseline = 'middle'
            ctx.fillStyle = ready ? '#ffffff' : '#26384e'
            ctx.fillText(text, 320, 92)
            const texture = new THREE.CanvasTexture(canvas)
            texture.colorSpace = THREE.SRGBColorSpace
            const material = new THREE.SpriteMaterial({map: texture, transparent: true, depthTest: false, depthWrite: false, opacity: ready ? 0 : 1})
            const mesh = new THREE.Sprite(material)
            mesh.renderOrder = 2
            mesh.scale.set(3.45, .97, 1)
            mesh.position.z = .12
            this.container.add(mesh)
            return mesh
        }
        this.startingScreen.loadingLabel = makeLabel('加载地图', false)
        this.startingScreen.startLabel = makeLabel('开始驾驶', true)

        // Progress
        this.resources.on('progress', (_progress) =>
        {
            // Update area
            this.startingScreen.area.floorBorder.material.uniforms.uAlpha.value = 1
            this.startingScreen.area.floorBorder.material.uniforms.uLoadProgress.value = _progress
        })

        // Ready
        const loadStartup = () => this.resources.loadStartup(this.config.cyberTruck).then(() =>
        {
            this.streamStatus.textContent = ''
            window.requestAnimationFrame(() =>
            {
                this.startingScreen.loadingLabel.visible = false
                this.startingScreen.area.activate()
                ready()
                if(!this.config.manualStart && (location.hash === '#requirements' || location.hash === '#build' || new URLSearchParams(location.search).has('map')))
                {
                    this.startingScreen.area.interact(false)
                    return
                }

                gsap.to(this.startingScreen.area.floorBorder.material.uniforms.uAlpha, { value: 0.3, duration: 0.3 })
                gsap.to(this.startingScreen.startLabel.material, { opacity: 1, duration: 0.3, delay: 0.3 })
            })
        })

        .catch(error =>
        {
            console.warn('出生区资源加载失败', error)
            this.streamStatus.textContent = '出生区加载中断，正在重试…'
            window.setTimeout(loadStartup, 3500)
        })
        loadStartup()

        // On interact, reveal
        this.startingScreen.area.on('interact', () =>
        {
            this.startingScreen.area.deactivate()
            gsap.to(this.startingScreen.area.floorBorder.material.uniforms.uProgress, { value: 0, duration: 0.3, delay: 0.4 })

            gsap.to(this.startingScreen.startLabel.material, { opacity: 0, duration: 0.3, delay: 0.4 })

            this.start()

            window.setTimeout(() =>
            {
                this.reveal.go()
            }, 600)
        })
    }

    setSounds()
    {
        this.sounds = new Sounds({
            debug: this.debugFolder,
            time: this.time
        })
    }

    setAxes()
    {
        this.axis = new THREE.AxesHelper()
        this.container.add(this.axis)
    }

    setControls()
    {
        this.controls = new Controls({
            config: this.config,
            sizes: this.sizes,
            time: this.time,
            camera: this.camera,
            sounds: this.sounds
        })
    }

    setMaterials()
    {
        this.materials = new Materials({
            resources: this.resources,
            debug: this.debugFolder
        })
    }

    setFloor()
    {
        this.floor = new Floor({
            debug: this.debugFolder
        })

        this.container.add(this.floor.container)
    }

    setShadows()
    {
        this.shadows = new Shadows({
            time: this.time,
            debug: this.debugFolder,
            renderer: this.renderer,
            camera: this.camera
        })
        this.container.add(this.shadows.container)
    }

    setPhysics()
    {
        this.physics = new Physics({
            config: this.config,
            debug: this.debug,
            scene: this.scene,
            time: this.time,
            sizes: this.sizes,
            controls: this.controls,
            sounds: this.sounds
        })

        this.container.add(this.physics.models.container)
    }

    setZones()
    {
        this.zones = new Zones({
            time: this.time,
            physics: this.physics,
            debug: this.debugFolder
        })
        this.container.add(this.zones.container)
    }

    setAreas()
    {
        this.areas = new Areas({
            config: this.config,
            resources: this.resources,
            debug: this.debug,
            renderer: this.renderer,
            camera: this.camera,
            car: this.car,
            sounds: this.sounds,
            time: this.time
        })

        this.container.add(this.areas.container)
    }

    setTiles()
    {
        this.tiles = new Tiles({
            resources: this.resources,
            objects: this.objects,
            debug: this.debug
        })
    }

    setWalls()
    {
        this.walls = new Walls({
            resources: this.resources,
            objects: this.objects
        })
    }

    setObjects()
    {
        this.objects = new Objects({
            time: this.time,
            resources: this.resources,
            materials: this.materials,
            physics: this.physics,
            shadows: this.shadows,
            sounds: this.sounds,
            debug: this.debugFolder
        })
        this.container.add(this.objects.container)

        // window.requestAnimationFrame(() =>
        // {
        //     this.objects.merge.update()
        // })
    }

    setCar()
    {
        this.car = new Car({
            time: this.time,
            resources: this.resources,
            objects: this.objects,
            physics: this.physics,
            shadows: this.shadows,
            materials: this.materials,
            controls: this.controls,
            sounds: this.sounds,
            renderer: this.renderer,
            camera: this.camera,
            debug: this.debugFolder,
            config: this.config
        })
        this.container.add(this.car.container)
    }

    setSections()
    {
        this.sections = {}
        this.nativeScenery = new NativeScenery(this.physics.world)
        this.roadSigns = new RoadSigns(this.time, this.camera)
        this.container.add(this.roadSigns.container)

        // Generic options
        const options = {
            roadSigns: this.roadSigns,
            sharedCars: this.sharedCars,
            config: this.config,
            time: this.time,
            resources: this.resources,
            camera: this.camera,
            renderer: this.renderer,
            controls: this.controls,
            physics: this.physics,
            passes: this.passes,
            objects: this.objects,
            areas: this.areas,
            zones: this.zones,
            walls: this.walls,
            tiles: this.tiles,
            shadows: this.shadows,
            debug: this.debugFolder
        }

        const mount = (name, Section, extra = {}) =>
        {
            const { x, y } = places[name]
            const start = sceneSnapshot(this)
            const section = new Section({ ...options, ...extra, x, y })
            this.sections[name] = section
            this.container.add(section.container)
            registerScenery(this, name, section, start)
        }

        mount('intro', IntroSection)
        mount('chat', ChatSection)
        mount('arcade', ArcadeSection)
        mount('requirements', RequirementShelf)
        mount('blog', BlogSection, { shelf: this.sections.requirements })
        this.sections.blog.addShortcut(this.physics.car, () => this.sharedCars.teleport())
        // Shared tiles connect the spawn to all three routes immediately.
        mount('crossroads', CrossroadsSection)
        const trail = places.mountain
        const trailSign = this.roadSigns.add(trail.label, trail.x, trail.y)
        const trailArea = this.areas.add({
            position: new THREE.Vector2(trail.x, trail.y - 2.5),
            halfExtents: new THREE.Vector2(2, 1.3)
        })
        trailArea.on('interact', () => openMountainRace())
        this.nativeScenery.add('mountain-sign', trail.label + '路牌', {roots:[trailSign], areas:[trailArea], points:[trail]})

        this.stream = new SectionStream({
            camera: this.camera,
            resources: this.resources,
            physics: this.physics,
            time: this.time,
            status: this.streamStatus
        })
        this.stream.add('projects', '项目区', places.projects.bounds, () => mount('projects', ProjectsSection))
        this.stream.add('information', '个人介绍区', places.information.bounds, () => mount('information', InformationSection))
        this.stream.add('playground', '游乐场', places.playground.bounds, () => mount('playground', PlaygroundSection))
        const mountEgg = (key, create) => {
            const start = sceneSnapshot(this)
            create()
            registerScenery(this, key, this.easterEggs, start)
        }
        this.stream.add('wigs', '彩蛋区', places.wigs.bounds, () => mountEgg('wigs', () => this.easterEggs.setWigs()))
        this.stream.add('konami', '彩蛋区', places.konami.bounds, () => mountEgg('konami', () => this.easterEggs.setKonamiScenery()))
    }

    setEasterEggs()
    {
        this.easterEggs = new EasterEggs({
            resources: this.resources,
            car: this.car,
            walls: this.walls,
            objects: this.objects,
            materials: this.materials,
            areas: this.areas,
            config: this.config,
            physics: this.physics
        })
        this.container.add(this.easterEggs.container)
    }
}
