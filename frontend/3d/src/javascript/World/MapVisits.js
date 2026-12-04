const endpoint = '/api/world/map-visit'
const round = value => Math.round(value * 1000) / 1000

export class MapVisitWriter {
    constructor(readPose, send = (url, options) => fetch(url, options)) {
        this.readPose = readPose
        this.send = send
        this.nextSave = 0
    }

    start(mapId) {
        this.session = {mapId, lease:'', seq:0, lastSaved:'', superseded:false}
        return this.flush()
    }

    tick() {
        if (this.pending || performance.now() < this.nextSave) return
        this.nextSave = performance.now() + 2000
        this.flush()
    }

    resume() {
        // A visit in another tab can take the lease while this tab is hidden.
        // Explicitly returning to this tab makes this its driver's current map.
        if (this.session && !this.session.claim) {
            this.session = {mapId:this.session.mapId, lease:'', seq:0, lastSaved:'', superseded:false}
            this.flush()
        }
    }

    flush() {
        const s = this.session
        if (!s || s.superseded) return Promise.resolve()
        if (!s.lease && s.claim) {
            // Leaving can race the initial claim. Once the lease arrives, send
            // the current pose for that same map before finishing the flush.
            s.afterClaim ??= s.claim.then(() => {
                s.afterClaim = null
                if (this.session === s && s.lease) return this.flush()
            })
            return s.afterClaim
        }
        const pose = this.readPose().map(round)
        if (!pose.every(Number.isFinite)) return Promise.resolve()
        const key = pose.join(',')
        if (key === s.lastSaved && !this.pending) return Promise.resolve()
        const seq = s.lease ? ++s.seq : 0
        const request = {mapId:s.mapId, position:pose.slice(0,3), quaternion:pose.slice(3), lease:s.lease, seq}
        const task = this.send(endpoint, {
            method:'PUT', credentials:'same-origin', cache:'no-store', keepalive:true,
            headers:{'Content-Type':'application/json', ...(this.accountId && {'X-Map-Account':this.accountId})}, body:JSON.stringify(request),
            signal:AbortSignal.timeout(5500)
        }).then(async response => {
            if (s !== this.session || seq !== s.seq) return
            if (response.status === 409) { s.superseded = true; return }
            if (!response.ok) throw new Error('停车位置尚未同步')
            const {lease} = await response.json()
            s.lease = lease
            s.lastSaved = key
        }).catch(() => {
            // The next visible driving tick retries using the latest chassis pose.
            this.nextSave = performance.now() + 3000
        }).finally(() => {
            if (this.pending === task) this.pending = null
            if (s.claim === task) s.claim = null
        })
        this.pending = task
        if (!s.lease) s.claim = task
        return task
    }
}

export default class MapVisits extends MapVisitWriter {
    constructor(world, send = (url, options) => fetch(url, options), page = window, doc = document) {
        super(() => {
            const {position:p, quaternion:q} = world.physics.car.chassis.body
            return [p.x,p.y,p.z,q.x,q.y,q.z,q.w]
        }, send)
        this.world = world
        world.time.on('tick', () => {
            if (doc.hidden) return
            if (this.deferredMap) {
                const {actions, touch} = world.controls
                if (actions.up || actions.down || actions.left || actions.right || touch?.joystick.active)
                    this.enter(this.deferredMap, null)
                return
            }
            this.tick()
        })
        doc.addEventListener('visibilitychange', () => {
            if (doc.hidden) this.flush()
            else this.resume()
        })
        page.addEventListener('pagehide', () => this.flush())
        page.addEventListener('pageshow', event => { if (event.persisted) this.resume() })
    }

    enter(mapId, visit, save = true, deferUntilDriving = false, arrival = null) {
        this.deferredMap = save && deferUntilDriving && !arrival ? mapId : null
        this.restoredPose = arrival ?? (save && !this.deferredMap && visit?.mapId === mapId
            ? [...visit.position, ...visit.quaternion] : null)
        if (this.restoredPose) {
            const body = this.world.physics.car.chassis.body
            this.world.sharedCars.place(body, this.restoredPose)
            body.previousPosition?.copy(body.position)
            body.interpolatedPosition?.copy(body.position)
            body.previousQuaternion?.copy(body.quaternion)
            body.interpolatedQuaternion?.copy(body.quaternion)
            this.world.physics.car.oldPosition?.copy(body.position)
        }
        if (!save || this.deferredMap) {
            this.session = null
            return Promise.resolve()
        }
        return this.start(mapId)
    }
}
