// Distances are metres along the course; s may span any number of laps.
export const ITEMS = {
    pulse: {name: '脉冲', hint: '干扰前方 150 米内最近的对手', color: '#ff865c'},
    slick: {name: '减速带', hint: '在身后留下一条持续 14 秒的减速带', color: '#f1bf62'},
    shield: {name: '护盾', hint: '6 秒内抵挡一次干扰', color: '#72e0ce'}
}
export const wrap = (value, length) => ((value % length) + length) % length
const kinds = Object.keys(ITEMS)

export class ItemRace {
    constructor(length, racers, onEvent = () => {}) {
        this.length = length
        this.racers = racers
        this.onEvent = onEvent
        this.traps = []
        this.clock = 0
        this.serial = 0
        this.stations = Array.from({length: 22}, (_, id) => ({
            id, s: length * (.012 + id / 22), kind: kinds[id % kinds.length], ready: 0, cycle: 0
        }))
    }
    emit(kind, actor, target, item) {
        const event = {kind, actor: actor.id, target: target?.id ?? null, item, time: this.clock}
        this.onEvent(event)
        return event
    }
    ahead(racer) {
        let nearest = null, range = 150
        for (const other of this.racers) {
            if (other === racer) continue
            const gap = wrap(other.s - racer.s, this.length)
            if (gap > .3 && gap < range) { nearest = other; range = gap }
        }
        return nearest
    }
    hit(owner, target, item) {
        if (target.shield > 0) {
            target.shield = 0
            return this.emit('blocked', owner, target, item)
        }
        target.speed *= .70
        target.slowed = item === 'slick' ? 2.8 : 2
        return this.emit('hit', owner, target, item)
    }
    use(racer) {
        const kind = racer.item
        if (!kind) return null
        if (kind === 'pulse') {
            const target = this.ahead(racer)
            if (!target) return this.emit('no-target', racer, null, kind)
            racer.item = null
            return this.hit(racer, target, kind)
        }
        racer.item = null
        if (kind === 'shield') racer.shield = 6
        if (kind === 'slick') this.traps.push({
            id: ++this.serial, owner: racer, s: wrap(racer.s - 4, this.length),
            lane: racer.lane, expires: this.clock + 14
        })
        return this.emit('used', racer, null, kind)
    }
    cross(racer, from, to) {
        if (to <= from) return
        const crossed = s => {
            const gap = wrap(s - from, this.length)
            return gap > 0 && gap <= to - from
        }
        for (const trap of this.traps) {
            if (trap.owner !== racer && Math.abs(trap.lane - racer.lane) <= 2.4 && crossed(trap.s)) {
                this.hit(trap.owner, racer, 'slick')
                this.traps = this.traps.filter(other => other !== trap)
                break
            }
        }
        if (racer.item) return
        const station = this.stations.find(box => box.ready <= this.clock && crossed(box.s))
        if (!station) return
        racer.item = station.kind
        station.ready = this.clock + 3
        station.cycle++
        station.kind = kinds[(station.id + station.cycle) % kinds.length]
        this.emit('pickup', racer, null, racer.item)
    }
    tick(dt) {
        this.clock += dt
        if (this.traps.length) this.traps = this.traps.filter(trap => trap.expires > this.clock)
        for (const r of this.racers) {
            r.shield = Math.max(0, r.shield - dt)
            r.slowed = Math.max(0, r.slowed - dt)
        }
    }
}
