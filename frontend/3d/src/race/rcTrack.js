// A capsule circuit in the X/Z ground plane, starting halfway along the home straight.
export const endX = 34
export const radius = 22
export const halfWidth = 5.5
export const length = 4 * endX + 2 * Math.PI * radius
const arc = Math.PI * radius
const clamp = (value, min, max) => Math.min(max, Math.max(min, value))
export function onLine(distance, offset = 0) {
    let s = ((distance + endX) % length + length) % length
    const r = radius + offset
    if (s < 2 * endX) return {x: s - endX, z: r, yaw: 0}
    s -= 2 * endX
    if (s < arc) {
        const a = s / radius
        return {x: endX + Math.sin(a)*r, z: Math.cos(a)*r, yaw: -a}
    }
    s -= arc
    if (s < 2 * endX) return {x: endX - s, z: -r, yaw: -Math.PI}
    const a = (s - 2 * endX) / radius
    return {x: -endX - Math.sin(a)*r, z: -Math.cos(a)*r, yaw: -Math.PI-a}
}
function projection(x,z) {
    const cx = clamp(x,-endX,endX)
    const dx = x-cx
    const r = Math.hypot(dx,z)
    let s
    if (x > endX) s = 2*endX + Math.atan2(dx,z)*radius
    else if (x < -endX) s = 4*endX + arc + Math.atan2(-dx,-z)*radius
    else s = z >= 0 ? x+endX : 3*endX+arc-x
    return {r, distance:(s-endX+length)%length, nx:dx/r, nz:z/r}
}
export function newCar() {
    return {...onLine(0), speed:0, progress:0, checkpoint:0}
}
export function drive(car, input, dt) {
    const before = projection(car.x,car.z)
    const braking = (input.brake && car.speed > 0) || (input.gas && car.speed < 0)
    const force = input.gas * (braking ? 32 : 19) - input.brake * (braking ? 32 : 10)
    car.speed = clamp(car.speed + force*dt,-8,25)
    const drag = (input.gas || input.brake ? .7 : 4) * dt
    car.speed = Math.sign(car.speed) * Math.max(0,Math.abs(car.speed)-drag)
    car.yaw += input.steer * clamp(car.speed/7,-1,1) * 2.15 * dt
    car.x += Math.cos(car.yaw)*car.speed*dt
    car.z += Math.sin(car.yaw)*car.speed*dt
    const after = projection(car.x,car.z)
    const edge = radius + clamp(after.r-radius,-halfWidth+.7,halfWidth-.7)
    if (Math.abs(after.r-edge) > .00001) {
        car.x += after.nx*(edge-after.r)
        car.z += after.nz*(edge-after.r)
        car.speed *= Math.exp(-5*dt)
    }
    let delta = after.distance-before.distance
    if (delta > length/2) delta -= length
    if (delta < -length/2) delta += length
    car.progress += delta
    car.checkpoint = Math.max(car.checkpoint,Math.floor(car.progress/(length/4)))
}
export function recover(car) {
    car.progress = car.checkpoint*length/4
    Object.assign(car,onLine(car.progress),{speed:0})
}
