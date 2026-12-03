import { CircuitDrive } from './drive.js'
import { ItemRace, wrap } from './items.js'
import { autoDrive } from './opponents.js'

export const LIVERIES = ['#f66e49','#40b9c9','#d0a244','#9a83cd']
const CALLSIGNS = ['岩隼','白浪','琥珀','鸢尾']
const lanes = [2.4,-2.4,2.5,-2.5]
export class RaceSession {
    constructor(route, humans = 1, onEvent = () => {}) {
        this.humans = humans
        this.racers = CALLSIGNS.map((name,id) => {
            const car = new CircuitDrive(route)
            car.place(car.n-10+id*2)
            const lane = lanes[id], [tx,ty] = car.geom[car.i]
            car.x -= ty*lane; car.y += tx*lane; car.off = lane
            return {id, name: id<humans?'P'+(id+1):name, car, gridLane:lane, lane,
                s: car.dist[car.i]-car.dist[car.n], speed:0,
                item:['pulse','slick','shield','pulse'][id], shield:0, slowed:0, think:2+id}
        })
        this.onEvent = onEvent
        this.items = new ItemRace(this.racers[0].car.dist.at(-1),this.racers,onEvent)
    }
    position(car) { return car.dist[car.i] + car.u*(car.dist[car.i+1]-car.dist[car.i]) }
    use(id) {return this.items.use(this.racers[id])}
    reset(id) {const r=this.racers[id];r.s-=r.car.u*(r.car.dist[r.car.i+1]-r.car.dist[r.car.i]);r.car.place(r.car.i);r.speed=0;r.lane=0}
    step(dt, controls) {
        const rules=this.items
        rules.tick(dt)
        for (const r of this.racers) {
            const car=r.car, old=r.s
            const input=controls[r.id] ?? autoDrive(r)
            const previous=this.position(car)
            car.speed=r.speed
            car.step(dt,input.gas,input.brake,input.turn)
            if(r.slowed>0) car.speed*=Math.exp(-.49*dt)
            r.speed=car.speed; r.lane=car.off
            const delta=wrap(this.position(car)-previous+rules.length/2,rules.length)-rules.length/2
            r.s+=delta
            rules.cross(r,old,r.s)
            if(car.message==='line') this.onEvent({kind:'lap',actor:r.id,time:car.last})
            if(car.message==='sector' && r.id<this.humans) {
                const gate = (car.next + car.gates.length - 1) % car.gates.length
                this.onEvent({kind:'sector',actor:r.id,gate})
            }
            if(r.id>=this.humans && rules.clock>=r.think) {
                r.think=rules.clock+1.6+r.id*.22
                if(r.item==='pulse' && !rules.ahead(r)) continue
                if(r.item==='shield' && !this.racers.some(o=>o!==r && o.item==='pulse' && rules.ahead(o)===r)) continue
                rules.use(r)
            }
        }
    }
    standings() {return [...this.racers].sort((a,b)=>b.s-a.s)}
}
