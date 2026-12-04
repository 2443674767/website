import MapVoice from '../javascript/World/MapVoice.js'
import WorldSocket from '../javascript/World/WorldSocket.js'
import { MapVisitWriter } from '../javascript/World/MapVisits.js'
import { readDirectory } from '../build/map-cloud.js'

// World positions store the two horizontal coordinates first, followed by altitude.
// Flight uses Three's Y-up scene and keeps aircraft quaternions in that scene basis.
function worldPose({position:p, quaternion:q}) {
    return [p.x, p.z, p.y, q.x, q.y, q.z, q.w].map(value => Math.round(value * 1000) / 1000)
}

export function createFlightRoom({map, scene, createDrone, getPose, voiceHost, account, visit, restorePose, onAccessLost}) {
    const token = Array.from(crypto.getRandomValues(new Uint8Array(32)), byte => byte.toString(16).padStart(2, '0')).join('')
    const headers = {'Content-Type':'application/json', Authorization:'Bearer ' + token}
    const endpoint = '/api/world/player?map_id=' + encodeURIComponent(map.id)
    const socket = new WorldSocket('public', token, map.id)
    const pilots = new Map()
    const sharedCars = {headers, mapId:map.id, channel:'public'}
    const toolbar = document.createElement('div')
    toolbar.className = 'map-chat-toolbar'
    voiceHost.append(toolbar)
    const voice = new MapVoice({sharedCars, mapChat:{root:voiceHost, toolbar, releaseDriving:() => {}}})
    voice.setPersonalMap(true)
    const visits = new MapVisitWriter(() => worldPose(getPose()))
    const lifecycle = new AbortController()
    let disposed = false, suspended = false, pending = false, next = 0, socketRetry = 0
    let transport = new AbortController()
    let departure

    function restore(directory) {
        if(disposed || !directory.account) return
        const saved = directory.visit
        if(saved?.mapId === map.id) {
            const [x,z,y] = saved.position
            restorePose?.({position:[x,y,z], quaternion:saved.quaternion})
        }
        visits.accountId = directory.account.id
        visits.start(map.id)
    }
    if(account === undefined) readDirectory().then(restore).catch(() => {})
    else restore({account, visit})

    function removePilot(id) {
        const {drone} = pilots.get(id)
        drone.removeFromParent()
        drone.userData.dispose?.()
        pilots.delete(id)
    }

    function renderPeers(rows) {
        const present = new Set()
        for(const {id,name,pose} of rows) {
            present.add(id)
            let pilot = pilots.get(id)
            if(!pilot) {
                const drone = createDrone()
                pilot = {drone, position:drone.position.clone(), quaternion:drone.quaternion.clone()}
                pilots.set(id,pilot)
                scene.add(drone)
            }
            pilot.drone.name = name
            pilot.position.set(pose[0],pose[2],pose[1])
            pilot.quaternion.fromArray(pose,3).normalize()
            if(!pilot.placed) {
                pilot.drone.position.copy(pilot.position)
                pilot.drone.quaternion.copy(pilot.quaternion)
                pilot.placed = true
            }
        }
        for(const id of pilots.keys()) if(!present.has(id)) removePilot(id)
    }

    async function frame(state, signal) {
        if(performance.now() >= socketRetry) {
            try { return await socket.request(state) }
            catch(error) {
                if(signal.aborted) throw error
                socketRetry = performance.now() + 10000
            }
        }
        const response = await fetch(endpoint, {method:'PUT', headers, body:JSON.stringify(state),
            signal:AbortSignal.any([signal, AbortSignal.timeout(4500)])})
        if(!response.ok) return {status:response.status}
        return response.json()
    }

    async function exchange() {
        pending = true
        const {signal} = transport
        try {
            const data = await frame({pose:worldPose(getPose())}, signal)
            if(signal.aborted) return
            if(data.status === 403 || data.status === 404) {
                visits.session = null
                dispose()
                onAccessLost?.()
                return
            }
            if(!data.self || !Array.isArray(data.peers)) throw new Error('飞行地图暂时无法同步')
            sharedCars.profile = data.self
            voice.connected()
            renderPeers(data.peers)
            next = performance.now() + 120
        } catch {
            if(signal.aborted) return
            voice.disconnected()
            renderPeers([])
            next = performance.now() + 1500
        } finally { if(!signal.aborted) pending = false }
    }

    function update(dt) {
        if(disposed || suspended || document.hidden) return
        if(!pending && performance.now() >= next) exchange()
        visits.tick()
        const alpha = 1 - Math.exp(-14 * dt)
        for(const {drone,position,quaternion} of pilots.values()) {
            drone.position.lerp(position,alpha)
            drone.quaternion.slerp(quaternion,alpha)
        }
    }

    function suspend() {
        if(suspended) return
        suspended = true
        visits.flush()
        transport.abort()
        socket.close()
        voice.disconnected()
        renderPeers([])
        departure = fetch(endpoint, {method:'DELETE', headers, keepalive:true,signal:AbortSignal.timeout(4000)}).catch(() => {})
    }

    function dispose() {
        if(disposed) return
        disposed = true
        suspend()
        lifecycle.abort()
        voice.dispose()
        toolbar.remove()
    }

    document.addEventListener('visibilitychange', () => {
        if(document.hidden) visits.flush()
        else if(!suspended) visits.resume()
    }, {signal:lifecycle.signal})
    window.addEventListener('pagehide', event => event.persisted ? suspend() : dispose(), {signal:lifecycle.signal})
    window.addEventListener('pageshow', async event => {
        if(!event.persisted || !suspended) return
        await departure
        if(disposed) return
        transport = new AbortController()
        suspended = pending = false
        next = socketRetry = 0
        visits.resume()
    }, {signal:lifecycle.signal})
    const race = {
        token,
        get ready() { return !disposed && !suspended && Boolean(sharedCars.profile) },
        get players() { return Array.from(pilots, ([id, pilot]) => ({id, name:pilot.drone.name})) },
        channelURL(path, params = {}) {
            return path + '?' + new URLSearchParams({...params, map_id:map.id})
        },
        async request(action, fields = {}, keepalive = false) {
            if(!this.ready) throw Error('飞行频道尚未连接，请稍后重试')
            const response = await fetch(this.channelURL('/api/world/mountain'), {
                method:'POST', headers, body:JSON.stringify({action,...fields}), keepalive, signal:AbortSignal.timeout(4500)
            })
            if(!response.ok) throw Error((await response.text()).trim())
            return response.json()
        }
    }
    return {update, dispose, race, get nickname() { return sharedCars.profile?.name } }
}
