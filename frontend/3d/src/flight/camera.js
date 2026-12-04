import {Ray, Vector3} from 'three'

const modes = ['跟随', '第一人称', '俯视']
const up = new Vector3(0,1,0)

export function createFlightCamera(camera, obstacles) {
    const eye = new Vector3(), look = new Vector3(), origin = new Vector3(), ray = new Ray()
    let mode = 0, viewHeading = 0, snap = true

    return {
        get label() { return modes[mode] },
        get showAircraft() { return mode !== 1 },
        next() {
            mode = (mode + 1) % modes.length
            snap = true
            return modes[mode]
        },
        reset() { snap = true },
        update(position, heading, dt) {
            origin.copy(position).y += .2
            if(mode === 1) {
                // Stabilize the onboard camera against rotor tilt. Stay inside the flight collision sphere.
                camera.position.set(0,.12,-.55).applyAxisAngle(up,heading).add(origin)
                look.set(0,0,-1).applyAxisAngle(up,heading).add(camera.position)
                camera.lookAt(look)
                return
            }

            const follow = snap ? 1 : 1 - Math.exp(-8 * dt)
            viewHeading += Math.atan2(Math.sin(heading-viewHeading), Math.cos(heading-viewHeading)) * follow
            if(mode === 2) {
                eye.set(0,Math.max(16,8/camera.aspect),6)
                look.set(0,0,-.8)
            } else {
                eye.set(0,2.45,Math.max(5.7,4/camera.aspect))
                look.set(0,.68,-3.7)
            }
            eye.applyAxisAngle(up,viewHeading).add(origin).lerpVectors(camera.position,eye,follow)
            ray.origin.copy(origin)
            ray.direction.subVectors(eye,origin).normalize()
            const reach = origin.distanceTo(eye) + .25
            const barrier = obstacles.rayIntersect(ray,reach)
            if(barrier && barrier.distance < reach) ray.at(Math.max(.18,barrier.distance-.25),eye)
            camera.position.copy(eye)
            camera.lookAt(look.applyAxisAngle(up,viewHeading).add(origin))
            snap = false
        }
    }
}
