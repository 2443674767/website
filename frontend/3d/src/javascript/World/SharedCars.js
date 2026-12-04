import { finish, labelFont } from './sceneInterface.js'
import {bindBody} from '../../garage/model.js'
import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import CANNON from 'cannon'
import WorldSocket from './WorldSocket.js'
import { carModels } from './Car.js'
import CarStickers from './CarStickers.js'
import RemoteMotion, { applyPoseDelta, playbackDelay } from './RemoteMotion.js'

const endpoint = '/api/world/player'
const nicknameKey = 'personal-hub-map-nickname'
const frameInterval = 125
const idleInterval = 375
const overviewInterval = 1000
const paintNames = new Set(['shadeWhite', 'shadeMetal'])
const tireNames = new Set(['shadeBlack'])
const forward = new THREE.Vector3()
const displacement = new THREE.Vector3()
const round = value => Math.round(value * 1000) / 1000

function validNickname(raw)
{
    if(typeof raw !== 'string' || /\p{Cc}/u.test(raw)) return ''
    const name = raw.trim()
    return Array.from(name).length <= 24 ? name : ''
}

function paint(source, names, material)
{
    for(const mesh of source.children)
    {
        if(names.has(mesh.material?.name)) mesh.material = material
    }
}

// Batch the rigid bodywork once per car model. Every visitor can still
// assign their own paint to the cloned meshes and steer four separate wheels.
function chassisTemplate(world, model)
{
    const chassis = world.objects.getConvertedMesh(model.scene.children, { duplicated: true })
    const groups = new Map()
    for(const mesh of chassis.children)
    {
        mesh.updateMatrix()
        // Three.js changes front-face winding for mirrored model parts.
        if(mesh.children.length || !mesh.isMesh || mesh.matrix.determinant() < 0) continue
        if(!groups.has(mesh.material)) groups.set(mesh.material, [])
        groups.get(mesh.material).push(mesh)
    }
    for(const [material, meshes] of groups)
    {
        if(meshes.length < 2) continue
        const parts = meshes.map(mesh => mesh.geometry.clone().applyMatrix4(mesh.matrix))
        const geometry = mergeGeometries(parts)
        for(const part of parts) part.dispose()
        if(!geometry) continue
        chassis.remove(...meshes)
        chassis.add(new THREE.Mesh(geometry, material))
    }
    return chassis
}

function nameplate(name)
{
    const canvas = document.createElement('canvas')
    const context = canvas.getContext('2d')
    const font = labelFont(28)
    context.font = font
    const width = text => context.measureText(text).width
    let lines = [name]
    if(width(name) > 386)
    {
        // Keep extended Chinese names legible at the same font size as a guest
        // number. Split near half the measured width, retaining emoji clusters.
        const chars = typeof Intl.Segmenter === 'function'
            ? Array.from(new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(name), item => item.segment)
            : Array.from(name)
        let split = 1
        while(split < chars.length - 1 && width(chars.slice(0, split).join('')) < width(name) / 2) split++
        lines = [chars.slice(0, split).join(''), chars.slice(split).join('')]
    }
    canvas.width = Math.max(256, Math.ceil(Math.max(...lines.map(width)) + 32))
    canvas.height = lines.length === 1 ? 64 : 96
    context.fillStyle = finish.ink
    context.beginPath()
    if(context.roundRect) context.roundRect(4, 4, canvas.width - 8, canvas.height - 8, 20)
    else context.rect(4, 4, canvas.width - 8, canvas.height - 8)
    context.fill()
    context.fillStyle = finish.white
    context.font = font
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    lines.forEach((line, index) => context.fillText(line, canvas.width / 2, 34 + index * 32))
    const map = new THREE.CanvasTexture(canvas)
    map.colorSpace = THREE.SRGBColorSpace
    const label = new THREE.Sprite(new THREE.SpriteMaterial({ map, depthWrite: false }))
    label.scale.set(2.15 * canvas.width / 256, .54 * canvas.height / 64, 1)
    label.position.z = 1.66
    return label
}

function disposeNameplate(label)
{
    label.material.map.dispose()
    label.material.dispose()
    label.removeFromParent()
}

function assembleCar(world, root, models, player, template)
{
    const clone = model => world.objects.getConvertedMesh(model.scene.children, { duplicated: true })
    const chassis = template.clone()
    const wheel = clone(models.wheel)
    wheel.position.set(0, 0, 0)
    paint(chassis, paintNames, world.materials.shades.items[player.body])
    paint(wheel, tireNames, world.materials.shades.items[player.tire])
    chassis.position.copy(world.car.chassis.offset)
    chassis.add(clone(models.antena), clone(models.backLightsBrake), clone(models.backLightsReverse))
    root.add(chassis)
    return world.physics.car.vehicle.wheelInfos.map((info, index) =>
    {
        const slot = new THREE.Group()
        slot.position.copy(info.chassisConnectionPointLocal)
        slot.position.z -= info.suspensionRestLength
        const tire = wheel.clone()
        if(index % 2 === 1) tire.rotation.z = Math.PI
        slot.add(tire)
        root.add(slot)
        return { slot, tire }
    })
}

class PeerCar
{
    constructor(world, player, serverTime)
    {
        this.world = world
        this.root = new THREE.Group()
        this.label = nameplate(player.name)
        this.root.add(this.label)
        world.container.add(this.root)

        this.motion = new RemoteMotion()
        this.headingInverse = new THREE.Quaternion()
        this.turn = 0

        const { chassisWidth, chassisDepth, chassisHeight, chassisOffset } = world.physics.car.options
        this.body = new CANNON.Body({ type: CANNON.Body.KINEMATIC })
        this.body.addShape(new CANNON.Box(new CANNON.Vec3(chassisDepth / 2, chassisWidth / 2, chassisHeight / 2)), chassisOffset.clone())
        this.update(player, serverTime)
        this.tick(-Infinity)
        world.physics.world.addBody(this.body)
    }

    get position()
    {
        return this.motion.latest.position
    }

    update(player, serverTime, playbackAtArrival)
    {
        if(this.profile && this.profile.name !== player.name)
        {
            const label = nameplate(player.name)
            disposeNameplate(this.label)
            this.label = label
            this.root.add(label)
        }
        this.profile = player
        if(this.motion.push(player, serverTime, playbackAtArrival)) this.discontinuity = true
    }

    mount(models, player, template)
    {
        const { world, root } = this
        this.wheels = assembleCar(world, root, models, player, template)
        this.shadow = world.shadows.add(root, { sizeX: 3, sizeY: 2, offsetZ: -.08 })
    }

    tick(playbackTime)
    {
        const { root } = this
        displacement.copy(root.position)
        const steering = this.motion.sample(playbackTime, root)
        this.body.position.copy(root.position)
        this.body.quaternion.copy(root.quaternion)
        this.body.aabbNeedsUpdate = true
        this.label.position.set(0, 0, 1.66).applyQuaternion(this.headingInverse.copy(root.quaternion).invert())

        if(!this.wheels) return
        forward.set(1, 0, 0).applyQuaternion(root.quaternion)
        if(!this.discontinuity) this.turn += displacement.subVectors(root.position, displacement).dot(forward) / this.world.physics.car.options.wheelRadius
        this.discontinuity = false
        for(const [index, { slot, tire }] of this.wheels.entries())
        {
            slot.rotation.z = index < 2 ? steering : 0
            tire.rotation.y = this.turn
        }
    }

    dispose()
    {
        this.world.physics.world.removeBody(this.body)
        if(this.shadow) this.world.shadows.remove(this.shadow)
        disposeNameplate(this.label)
        this.root.removeFromParent()
    }
}

export default class SharedCars
{
    constructor(world)
    {
        this.world = world
        this.channel = 'public'
        this.mapId = null
        this.joinRequested = false
        try { this.savedNickname = validNickname(localStorage.getItem(nicknameKey)) } catch { /* Storage is optional. */ }
        this.departures = new Map()
        this.token = Array.from(crypto.getRandomValues(new Uint8Array(32)), byte => byte.toString(16).padStart(2, '0')).join('')
        this.stickers = new CarStickers(world.container)
        this.peers = new Map()
        this.peerOrder = []
        this.chassisTemplates = new WeakMap()
        this.peerCursor = '0'
        this.messageCursor = '0-0'
        this.stockPaint = new Map()
        this.pendingMove = null
        this.modelRetryAt = 0

        for(const mesh of world.car.chassis.object.children)
        {
            if(paintNames.has(mesh.material?.name)) this.stockPaint.set(mesh, mesh.material)
        }
        for(const wheel of world.car.wheels.items)
        {
            for(const mesh of wheel.children)
            {
                if(tireNames.has(mesh.material?.name)) this.stockPaint.set(mesh, mesh.material)
            }
        }

        this.status = document.createElement('div')
        this.status.className = 'stream-status shared-cars-status'
        this.status.setAttribute('role', 'status')
        document.body.append(this.status)
        this.labelAnchor = new THREE.Group()
        world.container.add(this.labelAnchor)

        world.time.on('tick', () => this.tick())
        world.controls.on('action', action =>
        {
            if(action === 'reset') this.pendingMove = { respawn: true }
        })
        window.addEventListener('pagehide', () =>
        {
            this.resumeOnShow = this.joinRequested
            this.leave()
        })
        window.addEventListener('pageshow', event =>
        {
            if(event.persisted && this.resumeOnShow) this.join()
        })
    }

    channelURL(path, params = {})
    {
        const query = new URLSearchParams(params)
        if(this.mapId && this.mapId !== 'default') query.set('map_id', this.mapId)
        else if(this.channel !== 'public') query.set('channel_id', this.channel)
        return query.size ? path + '?' + query : path
    }

    switchMap(mapId)
    {
        if(this.mapId === mapId) return
        const resume = this.joinRequested
        this.leave()
        this.mapId = mapId
        this.hasDrivenRoom = false
        this.messageCursor = '0-0'
        this.world.mapChat?.resetChannel()
        this.world.mapChat?.setPersonalMap?.(mapId !== 'default')
        this.world.mapVoice?.setPersonalMap?.(mapId !== 'default')
        if(resume) this.join()
    }

    switchChannel(channel)
    {
        if(this.mapId !== 'default' || channel === this.channel) return
        this.leave()
        this.channel = channel
        this.hasDrivenRoom = false
        this.messageCursor = '0-0'
        this.world.mapChat.resetChannel()
        this.join()
    }

    async join()
    {
        this.joinRequested = true
        if(!this.mapId || this.headers) return
        const headers = { 'Content-Type': 'application/json', Authorization: 'Bearer ' + this.token }
        this.headers = headers
        // A fast A → B → A switch must finish the earlier departure from A
        // before the same driver's next presence update there.
        await this.departures.get(this.channelURL(endpoint))
        if(this.headers === headers)
        {
            this.activeHeaders = headers
            this.transport = new WorldSocket(this.channel, this.token, this.mapId)
            this.retryDelay = 500
            this.restoreNickname = true
            this.exchange()
        }
    }

    leave()
    {
        this.joinRequested = false
        if(!this.headers) return
        const headers = this.headers
        const endpointURL = this.channelURL(endpoint)
        this.world.mapVoice?.disconnected()
        this.headers = null
        this.status.textContent = ''
        clearTimeout(this.timer)
        this.transport?.close()
        this.transport = null
        this.rejectNickname('已离开当前频道，昵称未确认')
        if(this.activeHeaders === headers)
        {
            this.activeHeaders = null
            const departure = fetch(endpointURL, { method: 'DELETE', headers, keepalive: true,
                signal: AbortSignal.timeout(4000) }).catch(() => {}).finally(() =>
            {
                if(this.departures.get(endpointURL) === departure) this.departures.delete(endpointURL)
            })
            this.departures.set(endpointURL, departure)
        }
        this.stickers.clear()
        this.syncPeers([])
        this.peerCursor = '0'
        this.clearOverview()
        this.lastFrame = undefined
        this.clockOffset = undefined
        this.sentPose = null
        this.pendingMove = null
        this.applyProfile(null)
    }

    teleport()
    {
        this.pendingMove = { teleport: true }
    }

    clearOverview()
    {
        this.lastOverview = undefined
        this.overviewVersion = undefined
        this.overviewGuests = undefined
        this.world.mapOverview?.updatePlayers([])
        this.world.mapOverview?.setOnline(null)
    }

    updateOverview(frame)
    {
        this.lastOverview = this.lastFrame
        // The directory describes the order of this coordinate array. Never
        // combine coordinates from one roster with names and colors from another.
        const guests = frame.overviewGuests ?? (frame.overviewVersion === this.overviewVersion ? this.overviewGuests : null)
        if(!frame.overviewVersion || !Array.isArray(guests) || guests.length * 2 !== frame.overview.length)
        {
            this.overviewVersion = undefined
            return
        }
        this.overviewGuests = guests
        this.overviewVersion = frame.overviewVersion
        const players = []
        for(let i = 0; i < guests.length; i++)
        {
            const [id, name, body] = guests[i]
            if(id !== this.profile.id)
                players.push({ id, name, body, x: frame.overview[2 * i], y: frame.overview[2 * i + 1] })
        }
        this.world.mapOverview?.updatePlayers(players)
    }

    async privateDialogue(payload, signal)
    {
        if(this.mapId !== 'default') throw new Error('请在默认地图使用小助理私聊')
        const headers = this.headers
        if(!headers || !this.profile) throw new Error('正在连接地图，请稍后再试')
        const options = { headers, signal, credentials: 'same-origin', cache: 'no-store' }
        if(payload) Object.assign(options, { method: 'POST', body: JSON.stringify(payload) })
        const response = await fetch(this.channelURL('/chat/api/map/ai'), options)
        const data = await response.json().catch(() => ({}))
        if(headers !== this.headers) throw new Error('地图频道已切换，请重试')
        if(!response.ok)
        {
            const error = new Error(data.error || '私聊暂时不可用，请重试')
            error.code = data.code
            throw error
        }
        if(payload)
        {
            if(typeof data.answer !== 'string' || !data.answer.trim() || !data.turn_id || !data.conversation_id)
                throw new Error('未能确认回答，请重试')
        }
        else if(!data.owner_key || !Number.isSafeInteger(data.conversation_id) || !Array.isArray(data.turns))
            throw new Error('未能读取私聊记录，请重试')
        return data
    }

    async sendMessage(payload, assistant = false)
    {
        if(assistant && this.mapId !== 'default') throw new Error('请在默认地图向小助理公开提问')
        const headers = this.headers
        if(!headers || !this.profile) throw new Error('正在连接地图，稍后可发送')
        const controller = new AbortController()
        const timeout = setTimeout(() => controller.abort(), 5000)
        try
        {
            const url = this.channelURL(assistant ? '/api/world/assistant' : '/api/world/message')
            const response = await fetch(url, {
                method: 'POST', headers, body: JSON.stringify(payload), signal: controller.signal
            })
            if(response.status === 429) throw new Error('发送太快，请稍后再试')
            if(response.status === 409) throw new Error('正在重新加入地图，稍后再试')
            if(!response.ok) throw new Error('消息未确认，请重试')
            return await response.json()
        }
        catch(error)
        {
            if(error.name === 'AbortError' || error instanceof TypeError)
                throw new Error('网络连接中断，请重试')
            throw error
        }
        finally
        {
            clearTimeout(timeout)
        }
    }

    setNickname(value)
    {
        const name = validNickname(value)
        if(!name)
            return Promise.reject(new Error('昵称需为 1–24 个字符，不能包含控制字符'))
        if(!this.headers || !this.profile || !this.transport?.connected)
            return Promise.reject(new Error('正在连接地图，稍后再修改昵称'))
        if(this.pendingNickname) return Promise.reject(new Error('昵称正在保存'))
        return new Promise((resolve, reject) => { this.pendingNickname = { name, resolve, reject } })
    }

    rejectNickname(message)
    {
        this.pendingNickname?.reject(new Error(message))
        this.pendingNickname = null
    }

    makeInput(body, movement, started, fresh)
    {
        const { world } = this
        const state = { nearby: true, compact: true, peerCursor: this.peerCursor, after: this.messageCursor, cyberTruck: world.config.cyberTruck, ...movement }
        const nickname = this.pendingNickname?.name || (this.restoreNickname && this.savedNickname)
        if(nickname) state.nickname = nickname
        if(world.mapVisits?.restoredPose || (this.hasDrivenRoom && world.mapVisits?.session?.lease)) state.restore = true
        if(this.lastOverview == null || started - this.lastOverview >= overviewInterval)
        {
            state.overview = true
            state.overviewVersion = this.overviewVersion ?? '0'
        }
        if(this.profile && !fresh)
        {
            const pose = [...body.position.toArray(), body.quaternion.x, body.quaternion.y, body.quaternion.z, body.quaternion.w].map(round)
            const steering = round(world.physics.car.vehicle.wheelInfos[0].steering)
            if(movement || steering !== this.sentSteering || pose.some((value, i) => value !== this.sentPose?.[i]))
            {
                state.pose = pose
                state.steering = steering
            }
        }
        return state
    }

    applyFrame(frame, state, body, movement, started)
    {
        const { world } = this
        const serverTime = frame.serverTime ?? Date.now()
        const offset = serverTime - (started + this.lastFrame) / 2
        this.clockOffset ??= offset
        this.clockOffset += Math.max(-2, Math.min(2, (offset - this.clockOffset) * .1))
        this.hasDrivenRoom = true
        const joining = this.profile?.id !== frame.self.id
        if(state.nickname)
        {
            this.restoreNickname = false
            const pending = this.pendingNickname
            if(pending && pending.name === state.nickname)
            {
                if(frame.self.name === pending.name)
                {
                    this.savedNickname = pending.name
                    try { localStorage.setItem(nicknameKey, pending.name) } catch { /* Keep the session preference. */ }
                    this.pendingNickname = null
                    pending.resolve(frame.self.name)
                }
                else this.rejectNickname('服务器未确认该昵称')
            }
        }
        if(frame.spawned && this.savedNickname && this.savedNickname !== frame.self.name)
            this.restoreNickname = true
        if(frame.spawned || joining || frame.self.name !== this.profile?.name) this.applyProfile(frame.self)
        if(this.mapId === 'default' && (joining || !world.mapVoice?.session)) world.mapVoice?.connected()
        if(this.pendingMove === movement && body === world.physics.car.chassis.body)
        {
            this.pendingMove = null
            if(joining || frame.spawned || frame.blocked)
            {
                this.sentPose = null
                this.place(body, frame.self.pose)
            }
            else if(state.pose)
            {
                this.sentPose = state.pose
                this.sentSteering = state.steering
            }
        }
        if(!frame.peerDelta || state.peerCursor === this.peerCursor)
        {
            const applied = this.syncPeers(frame.peers, serverTime, frame)
            this.peerCursor = applied ? frame.peerCursor ?? '0' : '0'
        }
        world.mapOverview?.setOnline(frame.online)
        if(Array.isArray(frame.overview)) this.updateOverview(frame)
        if(Array.isArray(frame.messages))
        {
            world.mapChat?.receive(frame.messages, serverTime)
            this.messageCursor = frame.cursor
        }
        return !state.pose && !frame.spawned && serverTime - this.latestPeerMotion >= 500 ? idleInterval : frameInterval
    }

    async exchange()
    {
        const transport = this.transport
        if(!transport) return
        const fresh = !transport.connected
        if(fresh)
        {
            this.restoreNickname = true
            this.peerCursor = '0'
            this.sentPose = null
            this.overviewVersion = this.lastOverview = this.clockOffset = undefined
        }
        const body = this.world.physics.car.chassis.body
        const movement = this.profile && !fresh ? this.pendingMove : null
        const started = performance.now()
        let delay = frameInterval
        let scheduledFrom = started
        try
        {
            const state = this.makeInput(body, movement, started, fresh)
            let frame
            try { frame = await transport.request(state) }
            catch
            {
                if(transport !== this.transport) return
                this.rejectNickname('网络连接中断，昵称未确认')
                this.status.textContent = '共享地图连接中断，正在重连…'
                scheduledFrom = performance.now()
                delay = this.retryDelay
                this.retryDelay = Math.min(8000, delay * 2)
                return
            }
            if(transport !== this.transport) return
            if(frame?.error)
            {
                if(state.nickname && this.pendingNickname?.name === state.nickname)
                    this.rejectNickname(frame.error)
                if(state.nickname && (frame.status === 400 || frame.status === 409))
                    this.restoreNickname = false
                const full = frame.status === 429 && frame.error === 'shared map is full'
                this.status.textContent = full ? '共享地图已满，正在重试…'
                    : frame.status === 429 ? '地图同步过快，稍后重试…' : frame.error
                scheduledFrom = performance.now()
                delay = this.retryDelay
                this.retryDelay = Math.min(8000, delay * 2)
                return
            }
            this.retryDelay = 500
            this.lastFrame = performance.now()
            this.status.textContent = ''
            delay = this.applyFrame(frame, state, body, movement, started)
            this.lastFrameError = null
        }
        catch(error)
        {
            // A rendering or delta decoding failure is local. Recover from a
            // full frame without tearing down a healthy connection or voice call.
            this.peerCursor = '0'
            this.overviewVersion = this.lastOverview = undefined
            if(this.lastFrameError !== error.message) console.error('Shared map frame:', error)
            this.lastFrameError = error.message
            this.rejectNickname('地图状态更新失败，请重试')
        }
        finally
        {
            if(transport === this.transport)
                this.timer = setTimeout(() => this.exchange(), Math.max(0, delay - (performance.now() - scheduledFrom)))
        }
    }

    place(body, pose)
    {
        body.position.set(...pose.slice(0, 3))
        body.quaternion.set(...pose.slice(3))
        body.velocity.setZero()
        body.angularVelocity.setZero()
        body.aabbNeedsUpdate = true
        body.wakeUp()
    }

    applyProfile(profile)
    {
        this.profile = profile
        this.world.mapNickname?.update(profile)
        if(this.label) disposeNameplate(this.label)
        this.label = profile ? nameplate(profile.name) : null
        if(this.label) this.labelAnchor.add(this.label)
        for(const [mesh, original] of this.stockPaint)
        {
            const color = tireNames.has(original.name) ? profile?.tire : profile?.body
            mesh.material = this.world.materials.shades.items[color] || original
        }
    }

    syncPeers(players, serverTime, frame = {})
    {
        const playback = this.lastFrame + this.clockOffset - playbackDelay
        const removed = frame.peerDelta ? frame.departed ?? [] : new Set(this.peers.keys())
        const poses = frame.poses ?? []
        if(!Array.isArray(players) || !Array.isArray(poses) ||
            players.some(player => !player?.id || !Array.isArray(player.pose) ||
                player.pose.length !== 7 || !player.pose.every(Number.isFinite))) return false
        // Validate the whole delta before mutating a single wire pose. Asking
        // for cursor 0 will recover any missing slot or incompatible mask.
        for(const delta of poses)
        {
            if(!Array.isArray(delta) || !delta.every(Number.isFinite)) return false
            const [slot, , mask] = delta
            if(!Number.isInteger(slot) || !this.peers.has(this.peerOrder[slot]) ||
                !Number.isInteger(mask) || mask < 0 || mask > 511) return false
            let count = 0
            for(let bits = mask; bits; bits &= bits - 1) count++
            if(delta.length !== 3 + count) return false
        }
        for(const delta of poses)
        {
            const peer = this.peers.get(this.peerOrder[delta[0]])
            applyPoseDelta(peer.profile, delta, serverTime)
            peer.update(peer.profile, serverTime, playback)
        }
        for(const player of players)
        {
            if(!frame.peerDelta) removed.delete(player.id)
            let peer = this.peers.get(player.id)
            if(!peer || player.body !== peer.profile.body || player.tire !== peer.profile.tire ||
                player.cyberTruck !== peer.profile.cyberTruck)
            {
                peer?.dispose()
                peer = new PeerCar(this.world, player, serverTime)
                this.peers.set(player.id, peer)
            }
            else peer.update(player, serverTime, playback)
        }
        for(const id of removed)
        {
            this.peers.get(id)?.dispose()
            this.peers.delete(id)
        }
        if(!frame.peerDelta || players.length || removed.length)
            this.peerOrder = Array.from(this.peers.keys()).sort()
        this.latestPeerMotion = -Infinity
        for(const peer of this.peers.values())
        {
            this.latestPeerMotion = Math.max(this.latestPeerMotion, peer.motion.latest.at)
            if(!peer.wheels) this.mountPeer(peer, peer.profile)
        }
        return true
    }

    async mountainCar(player, local = false)
    {
        const world = this.world
        await world.resources.loadGroup(player.cyberTruck ? 'cyberTruck' : 'defaultCar')
        const models = carModels(world.resources.items, player.cyberTruck)
        if(!this.chassisTemplates.has(models.chassis))
            this.chassisTemplates.set(models.chassis, chassisTemplate(world, models.chassis))
        const root = new THREE.Group()
        const wheels = assembleCar(world, root, models, player, this.chassisTemplates.get(models.chassis))
        const label = nameplate(player.name)
        label.position.z = 2
        root.add(label)
        const chassis = root.children[0]
        const unbind = local && bindBody(chassis, [...chassis.children], body => { body.position.z = -.07 })
        return { root, wheels, dispose: () => { if(unbind) unbind(); disposeNameplate(label) } }
    }

    mountPeer(peer, player)
    {
        const { world } = this
        const models = carModels(world.resources.items, player.cyberTruck)
        if(Object.values(models).every(Boolean))
        {
            if(!this.chassisTemplates.has(models.chassis))
                this.chassisTemplates.set(models.chassis, chassisTemplate(world, models.chassis))
            peer.mount(models, player, this.chassisTemplates.get(models.chassis))
        }
        else if(performance.now() >= this.modelRetryAt)
        {
            this.modelRetryAt = performance.now() + 3000
            world.resources.loadGroup(player.cyberTruck ? 'cyberTruck' : 'defaultCar').catch(() => {})
        }
    }

    tick()
    {
        this.labelAnchor.position.copy(this.world.physics.car.chassis.body.position)
        const now = performance.now()
        // A network retry can take several seconds. Retain the same meshes
        // until the room confirms a departure or its 12-second lease expires.
        if(this.lastFrame != null && now - this.lastFrame >= 12000)
        {
            this.syncPeers([])
            this.peerCursor = '0'
            this.clearOverview()
            this.lastFrame = undefined
        }
        const playbackTime = now + this.clockOffset - playbackDelay
        for(const peer of this.peers.values()) peer.tick(playbackTime)
        this.stickers.update(now, this.profile?.id, this.labelAnchor.position, this.peers)
    }
}
