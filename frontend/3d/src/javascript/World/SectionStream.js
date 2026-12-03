import CANNON from 'cannon'

// Bounds include the outermost scenery and approach tiles. Cannon blocks an
// unfinished section from every direction until its real collision bodies exist.
export default class SectionStream
{
    constructor({ resources, physics, time, status })
    {
        this.resources = resources
        this.physics = physics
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

    update(now)
    {
        const { x, y } = this.physics.car.chassis.body.position
        let nearest = Infinity
        let message = ''
        for(const region of this.regions)
        {
            if(region.state === 'ready') continue
            const [left, right, bottom, top] = region.bounds
            const dx = Math.max(left - x, 0, x - right)
            const dy = Math.max(bottom - y, 0, y - top)
            const distance = Math.hypot(dx, dy)

            if(distance <= 18 && region.state === 'idle' && now >= region.retryAt)
            {
                this.load(region)
            }
            if(distance < 4 && distance < nearest)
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
    }
}
