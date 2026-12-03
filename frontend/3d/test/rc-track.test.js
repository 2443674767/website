import test from 'node:test'
import assert from 'node:assert/strict'
import {drive, length, newCar, onLine, recover} from '../src/race/rcTrack.js'

test('a forward-driven car follows three complete laps across the start seam', () => {
    const car = newCar()
    for(let step=0;step<60*120 && car.progress<3*length;step++){
        const target=onLine(car.progress+5)
        const angle=Math.atan2(target.z-car.z,target.x-car.x)-car.yaw
        const steer=Math.max(-1,Math.min(1,Math.atan2(Math.sin(angle),Math.cos(angle))*2.5))
        drive(car,{steer, gas:1, brake:0},1/60)
    }
    assert.ok(car.progress>=3*length)
    assert.equal(car.checkpoint,12)
})

test('reversing across the start cannot earn a lap; recovery restores the last gate', () => {
    const car=newCar()
    for(let i=0;i<120;i++) drive(car,{steer:0,gas:0,brake:1},1/60)
    assert.ok(car.progress<0)
    assert.equal(car.checkpoint,0)
    recover(car)
    assert.deepEqual(car,newCar())
})
