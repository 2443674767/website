import { finish } from '../sceneInterface.js'
import * as THREE from 'three'
import Project from './Project.js'
import BoardViewer from './BoardViewer.js'
import ExhibitPatrol from './ExhibitPatrol.js'
import LabMapBoard from './LabMapBoard.js'
import gsap from 'gsap'

function boardBezel(plane)
{
    plane.geometry.computeBoundingBox()
    const { min, max } = plane.geometry.boundingBox
    const pad = 0.048
    const x = min.x - pad, y = min.z - pad, right = max.x + pad, top = max.z + pad
    const shape = new THREE.Shape()
    shape.moveTo(x + pad, y)
    shape.lineTo(right - pad, y)
    shape.quadraticCurveTo(right, y, right, y + pad)
    shape.lineTo(right, top - pad)
    shape.quadraticCurveTo(right, top, right - pad, top)
    shape.lineTo(x + pad, top)
    shape.quadraticCurveTo(x, top, x, top - pad)
    shape.lineTo(x, y + pad)
    shape.quadraticCurveTo(x, y, x + pad, y)
    shape.holes.push(new THREE.Path([
        new THREE.Vector2(min.x, min.z), new THREE.Vector2(min.x, max.z),
        new THREE.Vector2(max.x, max.z), new THREE.Vector2(max.x, min.z)
    ]))
    const bezel = new THREE.Mesh(new THREE.ShapeGeometry(shape, 4),
        new THREE.MeshBasicMaterial({ color: finish.silver, side: THREE.DoubleSide }))
    bezel.rotation.x = Math.PI / 2
    bezel.position.y = min.y - .008
    return bezel
}

export default class ProjectsSection
{
    constructor(_options)
    {
        // Options
        this.time = _options.time
        this.resources = _options.resources
        this.camera = _options.camera
        this.renderer = _options.renderer
        this.passes = _options.passes
        this.objects = _options.objects
        this.shadows = _options.shadows
        this.areas = _options.areas
        this.zones = _options.zones
        this.tiles = _options.tiles
        this.roadSigns = _options.roadSigns
        this.debug = _options.debug
        this.x = _options.x
        this.y = _options.y

        // Debug
        if(this.debug)
        {
            this.debugFolder = this.debug.addFolder('projects')
            this.debugFolder.open()
        }

        // Set up
        this.items = []

        this.interDistance = 24
        this.positionRandomess = 5
        this.projectHalfWidth = 9

        this.container = new THREE.Object3D()
        this.container.matrixAutoUpdate = false
        this.container.updateMatrix()

        this.setGeometries()
        this.setMeshes()
        this.setList()
        this.setZone()

        // Add all project from the list
        for(const _options of this.list)
        {
            this.add(_options)
        }
        const annualExhibit = this.items[2]
        const labBoard = annualExhibit.boards.items.at(-1)
        labBoard.name = '实验室仿真地图'
        labBoard.href = '/work/2026work.html#lab-map'
        this.viewer = new BoardViewer(this.items, this.camera, this.time)
        this.labMap = new LabMapBoard({
            board: labBoard,
            camera: this.camera,
            renderer: this.renderer,
            resources: this.resources,
            time: this.time,
            releaseDriving: () => _options.controls.releaseActions()
        })
        this.setPatrol(annualExhibit)
    }

    setGeometries()
    {
        this.geometries = {}
        this.geometries.floor = new THREE.PlaneGeometry(16, 8)
    }

    setMeshes()
    {
        this.meshes = {}

        // this.meshes.boardStructure = this.objects.getConvertedMesh(this.resources.items.projectsBoardStructure.scene.children, { floorShadowTexture: this.resources.items.projectsBoardStructureFloorShadowTexture })
        this.resources.items.areaOpenTexture.magFilter = THREE.NearestFilter
        this.resources.items.areaOpenTexture.minFilter = THREE.LinearFilter
        this.meshes.boardPlane = this.resources.items.projectsBoardPlane.scene.children[0]
        this.meshes.boardBezel = boardBezel(this.meshes.boardPlane)
        this.meshes.areaLabel = new THREE.Mesh(new THREE.PlaneGeometry(2, 0.5), new THREE.MeshBasicMaterial({ transparent: true, depthWrite: false, color: finish.blue, alphaMap: this.resources.items.areaOpenTexture }))
        this.meshes.areaLabel.matrixAutoUpdate = false
    }

    setList()
    {
        this.list = [
            {
                name: 'My GitHub',
                profileBoard: true,
                boardImages:
                [
                    this.resources.items.projectsGitHubProfile
                ],
                floorTexture: this.resources.items.projectsHelloGitHubFloorTexture,
                link:
                {
                    href: 'https://github.com/2443674767',
                    // 控制按钮的位置
                    x: - 5.8,
                    y: - 4.5,
                    // 控制open按钮大小（0,0）的时候无边框
                    halfExtents:
                    {
                        x: 2,
                        y: 1
                    }
                },
                distinctions:
                [
                    // 一个3d模型的图标,xy是坐标轴位置
                    { type: 'fwa', x: 4.15, y: 5.15 }
                ]
            },
            {
                name: 'My Learning Way',
                roadLabel: '2025 年度工作',
                boardImages:
                [
                    this.resources.items.projectsWorksAFloor,
                    this.resources.items.projectsWorksBFloor,
                    this.resources.items.projectsWorksCFloor
                ],
                floorTexture: this.resources.items.projectsWorksAFloorTexture,
                link:
                {
                    href: 'https://zhangyuan.click/work/2025work.html',
                    x: - 4.8,
                    y: - 3.3,
                    halfExtents:
                    {
                        x: 3.2,
                        y: 1.5
                    }
                },
                distinctions:
                [
                    { type: 'awwwards', x: 3.95, y: 4.15 },
                    { type: 'fwa', x: 5.6, y: 4.15 },
                    { type: 'cssda', x: 7.2, y: 4.15 }
                ]
            },
            {
                name: '2026 技术回顾',
                roadLabel: '2026 技术回顾',
                fullColor: true,
                boardSpacing: 5.7,
                boardImages: [
                    this.resources.items.projects2026Robotics,
                    this.resources.items.projects2026Simulation,
                    this.resources.items.projects2026AI,
                    this.resources.items.projectsLabMapPoster
                ],
                floorTexture: this.resources.items.projects2026FloorTexture,
                floorIsMask: true,
                link: {
                    href: '/work/2026work.html',
                    x: -5.15,
                    y: -5.65,
                    halfExtents: { x: 2.65, y: 1.35 }
                }
            }
        ]
    }
    setZone()
    {
        const left = this.x - this.projectHalfWidth - 6
        const right = this.x + (this.list.length - 1) * this.interDistance + this.projectHalfWidth + 5

        const zone = this.zones.add({
            position: { x: (left + right) / 2, y: this.y },
            halfExtents: { x: (right - left) / 2, y: 12 },
            data: { cameraAngle: 'projects' }
        })

        zone.on('in', (_data) =>
        {
            this.camera.angle.set(_data.cameraAngle)
            gsap.to(this.passes.horizontalBlurPass.material.uniforms.uStrength.value, { x: 0, duration: 2 })
            gsap.to(this.passes.verticalBlurPass.material.uniforms.uStrength.value, { y: 0, duration: 2 })
        })

        zone.on('out', () =>
        {
            this.camera.angle.set('default')
            gsap.to(this.passes.horizontalBlurPass.material.uniforms.uStrength.value, { x: this.passes.horizontalBlurPass.strength, duration: 2 })
            gsap.to(this.passes.verticalBlurPass.material.uniforms.uStrength.value, { y: this.passes.verticalBlurPass.strength, duration: 2 })
        })
    }

    setPatrol(exhibit)
    {
        const toggle = document.querySelector('.patrol-toggle')
        let loading = false
        let retryAt = 0
        this.time.on('tick', () =>
        {
            const { x, y } = this.camera.target
            if(Math.hypot(x - exhibit.x, y - exhibit.y) > 23) return
            if(this.patrol)
            {
                this.patrol.update(this.time.delta)
                return
            }
            if(loading || this.time.elapsed < retryAt) return

            loading = true
            this.resources.loadGroup('projectPatrol').then(() =>
            {
                const items = this.resources.items
                const autoplay = !window.matchMedia('(prefers-reduced-motion: reduce)').matches
                this.patrol = new ExhibitPatrol(items.projects2026Unitree.scene, exhibit.x, exhibit.y, items.matcapGrayTexture, autoplay)
                this.container.add(this.patrol.container)
                this.shadows.add(this.patrol.container, { sizeX: 2.75, sizeY: 1.45, offsetZ: 0, alpha: 0.55 })
                const updateLabel = () => { toggle.textContent = this.patrol.running ? '暂停机械狗巡检' : '继续机械狗巡检' }
                toggle.addEventListener('click', () =>
                {
                    this.patrol.running = !this.patrol.running
                    updateLabel()
                })
                updateLabel()
                toggle.hidden = false
            }).catch(error =>
            {
                retryAt = this.time.elapsed + 5000
                console.warn('2026 展区巡检模型加载失败', error)
            }).finally(() => { loading = false })
        })
    }

    add(_options)
    {
        const x = this.x + this.items.length * this.interDistance
        let y = this.y
        if(this.items.length > 0)
        {
            y += (Math.random() - 0.5) * this.positionRandomess
        }

        // Create project
        const project = new Project({
            time: this.time,
            resources: this.resources,
            objects: this.objects,
            areas: this.areas,
            geometries: this.geometries,
            meshes: this.meshes,
            debug: this.debugFolder,
            x: x,
            y: y,
            ..._options
        })

        this.container.add(project.container)

        // Add tiles
        if(this.items.length >= 1)
        {
            const previousProject = this.items[this.items.length - 1]
            const start = new THREE.Vector2(previousProject.x + this.projectHalfWidth, previousProject.y)
            const end = new THREE.Vector2(project.x - this.projectHalfWidth, project.y)
            const delta = end.clone().sub(start)
            this.roadSigns.add(_options.roadLabel, start.x + 1, start.y - 2.2, delta)
            this.tiles.add({
                start: start,
                delta: delta
            })
        }

        // Save
        this.items.push(project)
    }
}
