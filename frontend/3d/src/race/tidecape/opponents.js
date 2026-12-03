// Steering and braking feed the same vehicle simulation as keyboard input.
export function autoDrive(racer) {
    const car = racer.car, points = car.p, speed = Math.abs(car.speed)
    const look = (car.i + Math.max(3, Math.round(2 + speed * .155))) % car.n
    const g = car.geom[look], lane = racer.gridLane
    const aim = Math.atan2(points[look][1] + g[0]*lane - car.y, points[look][0] - g[1]*lane - car.x)
    const error = Math.atan2(Math.sin(aim-car.yaw), Math.cos(aim-car.yaw))
    let limit = 38.5 + racer.id
    for (let k = 2; k < 32; k += 2) {
        const a = car.geom[(car.i+k)%car.n], b = car.geom[(car.i+k+2)%car.n]
        const angle = Math.abs(Math.atan2(a[0]*b[1]-a[1]*b[0], a[0]*b[0]+a[1]*b[1]))
        const cornerSpeedSquared = 8.1 / Math.max(.0001, angle / 8)
        limit = Math.min(limit, Math.sqrt(cornerSpeedSquared + 14*Math.max(0,k*4-20)))
    }
    return {gas: speed < limit-.25, brake: speed > limit+.5, turn: Math.max(-1,Math.min(1,error*1.75))}
}
