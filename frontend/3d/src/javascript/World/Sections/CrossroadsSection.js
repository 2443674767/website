import * as THREE from 'three'

export default class CrossroadsSection
{
    constructor(_options)
    {
        // Options
        this.time = _options.time
        this.resources = _options.resources
        this.objects = _options.objects
        this.areas = _options.areas
        this.tiles = _options.tiles
        this.debug = _options.debug
        this.x = _options.x
        this.y = _options.y

        // Set up
        this.container = new THREE.Object3D()
        this.container.matrixAutoUpdate = false

        this.setTiles()
        const signs = _options.roadSigns
        const { x, y } = this
        _options.camera.crossroadsFocus = new THREE.Vector2(x, y)
        signs.add('中央广场', x - 3.7, y + 3.5)
        signs.add('长城联系展区', x + 2.6, y - 8.5, new THREE.Vector2(0, -1))
        signs.add('保龄球场', x - 7.6, y - 2.2, new THREE.Vector2(-1, 0))
        signs.add('项目画板', x + 7.6, y + 2.2, new THREE.Vector2(1, 0))
        signs.add('起点广场', x + 2.5, y + 8.5, new THREE.Vector2(0, 1))
    }

    setTiles()
    {
        // To intro
        this.tiles.add({
            start: new THREE.Vector2(this.x, - 10),
            delta: new THREE.Vector2(0, this.y + 14)
        })

        // Keep the approach to the north gate visible while its region loads.
        this.tiles.add({
            start: new THREE.Vector2(this.x, this.y - 12.5),
            delta: new THREE.Vector2(0, -3)
        })

        // To projects
        this.tiles.add({
            start: new THREE.Vector2(this.x + 12.5, this.y),
            delta: new THREE.Vector2(7.5, 0)
        })

        // To playground
        this.tiles.add({
            start: new THREE.Vector2(this.x - 13, this.y),
            delta: new THREE.Vector2(- 6, 0)
        })
    }
}
