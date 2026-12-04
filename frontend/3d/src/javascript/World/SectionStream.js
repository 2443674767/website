import CANNON from 'cannon'

// Bounds include the outermost scenery and approach tiles. Cannon blocks an
// unfinished section from every direction until its real collision bodies exist.
function distanceToBounds({ x, y }, [left, right, bottom, top])
{
    return Math.hypot(Math.max(left - x, 0, x - right), Math.max(bottom - y, 0, y - top))
}

export default class SectionStream
{
    constructor({ resources, physics, camera, time, status })
    {
        this.resources = resources
        this.physics = physics
        this.camera = camera
        this.status = status
        this.regions = []
        time.on('tick', () => this.update(time.elapsed))
    }

    add(name, label, bounds, mount)
    {
        const [left, right, bottom, top] = bounds
        const barrier = new CANNON.Body({
            mass: 0,
            position: new CANNON.Vec3((left + right) / 2, (bottom + top) / 2, 0),
            shape: new CANNON.Box(new CANNON.Vec3((right - left) / 2, (top - bottom) / 2, 20))
        })
        this.physics.world.addBody(barrier)
        this.regions.push({ name, label, bounds, barrier, mount, state: 'idle', retryAt: 0 })
    }

    requestRegions(names)
    {
        for(const region of this.regions)
        {
            if(!names || names.has(region.name)) region.requested = true
        }
    }

    whenReady(name)
    {
        const region = this.regions.find(region => region.name === name)
        if(!region || region.state === 'ready') return Promise.resolve()
        region.requested = true
        region.ready ??= new Promise(resolve => { region.onReady = resolve })
        return region.ready
    }

    clearForCar(x, y)
    {
        const half = this.physics.car.chassis.shape.halfExtents
        const radius = Math.hypot(half.x, half.y)
        const covering = this.regions.filter(region => distanceToBounds({x, y}, region.bounds) <= radius)
        return Promise.all(covering.map(region => this.whenReady(region.name)))
    }

    update(now)
    {
        const car = this.physics.car.chassis.body.position
        const focus = this.camera?.buildOrbit?.target ?? (this.camera?.mode === 'free' ? this.camera.orbitControls.target : car)
        let nearest = Infinity
        let message = ''
        for(const region of this.regions)
        {
            if(region.state === 'ready') continue
            const carDistance = distanceToBounds(car, region.bounds)
            const distance = focus === car ? carDistance : Math.min(carDistance, distanceToBounds(focus, region.bounds))

            if((distance <= 18 || region.requested) && region.state === 'idle' && now >= region.retryAt)
            {
                this.load(region)
            }
            if(region.onReady || (distance < 4 && distance < nearest))
            {
                nearest = distance
                message = region.state === 'idle'
                    ? region.label + '加载中断，正在重试…'
                    : '正在加载' + region.label + '…'
            }
        }
        if(message !== this.status.textContent) this.status.textContent = message
    }

    async load(region)
    {
        region.state = 'loading'
        try
        {
            await this.resources.loadGroup(region.name)
        }
        catch(error)
        {
            console.warn('区域资源加载失败', region.name, error)
            region.state = 'idle'
            region.retryAt = this.physics.time.elapsed + 3500
            return
        }
        region.mount()
        this.physics.world.removeBody(region.barrier)
        region.state = 'ready'
        region.onReady?.()
    }
}
