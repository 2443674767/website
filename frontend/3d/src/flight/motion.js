import { Box3, MathUtils, Sphere, Vector3 } from 'three'

const flightLimits = new Box3(new Vector3(-108, -48, -152), new Vector3(108, 76, 75))

export class FlightMotion {
    constructor(spawn) {
        this.spawn = spawn.clone()
        this.body = new Sphere(spawn.clone(), 1.12)
        this.position = this.body.center
        this.velocity = new Vector3()
        this.target = new Vector3()
        this.reset()
    }

    reset(position = this.spawn, heading = 0) {
        this.position.copy(flightLimits.containsPoint(position) ? position : this.spawn)
        this.heading = Number.isFinite(heading) ? heading : 0
        this.velocity.set(0, 0, 0)
        this.yawSpeed = 0
    }

    update(input, elapsed, obstacles) {
        if(!Number.isFinite(this.position.lengthSq())) this.reset()
        const dt = Math.min(0.08, elapsed)
        this.yawSpeed = MathUtils.damp(this.yawSpeed, -input.turn * 1.65, 9, dt)
        this.heading += this.yawSpeed * dt
        const speed = input.forward * (input.forward >= 0 ? 12 : 7)
        this.target.set(-Math.sin(this.heading) * speed, input.lift * 6.5, -Math.cos(this.heading) * speed)
        this.velocity.lerp(this.target, 1 - Math.exp(-5 * dt))

        // Short steps keep rotor clearance even against thin bridge decks and pillars.
        const steps = Math.max(1, Math.ceil(this.velocity.length() * dt / (this.body.radius * 0.4)))
        for(let step = 0; step < steps; step++) {
            this.position.addScaledVector(this.velocity, dt / steps)
            for(let pass = 0; pass < 3; pass++) {
                const hit = obstacles?.sphereIntersect(this.body)
                if(!hit || hit.depth < 0.00001) break
                this.position.addScaledVector(hit.normal, hit.depth + 0.0001)
                const inward = this.velocity.dot(hit.normal)
                if(inward < 0) this.velocity.addScaledVector(hit.normal, -inward)
            }
            for(const axis of ['x', 'y', 'z']) {
                const limited = MathUtils.clamp(this.position[axis], flightLimits.min[axis], flightLimits.max[axis])
                if(limited !== this.position[axis]) {
                    this.position[axis] = limited
                    this.velocity[axis] = 0
                }
            }
        }
    }
}
