import '../../style/map-voice.css'
import { attachCallMicrophone, openCallMicrophone } from '../../../../../tcp_comm/frontend/src/callMicrophone.js'

const voiceAPI = '/chat/api/map'
const channelAPI = '/api/world/channels'
const replies = { accept: '接受了邀请', decline: '拒绝了邀请', failed: '未能加入语音', timeout: '未接听', offline: '已离线' }

function element(tag, className, label)
{
    const node = document.createElement(tag)
    node.className = className
    if(label) node.textContent = label
    return node
}

function button(className, label, action)
{
    const node = element('button', className, label)
    node.type = 'button'
    node.addEventListener('click', action)
    return node
}

function roomQuery(session)
{
    return new URLSearchParams(session.mapId && session.mapId !== 'default'
        ? { map_id: session.mapId } : { channel_id: session.channel })
}

async function request(session, path, { method = 'GET', body, callID } = {})
{
    const query = roomQuery(session)
    if(callID) query.set('call_id', callID)
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 15000)
    try
    {
        const response = await fetch(path + '?' + query, {
            method, headers: session.headers, signal: controller.signal, keepalive: method === 'DELETE',
            body: body === undefined ? undefined : JSON.stringify(body)
        })
        if(method === 'DELETE' && response.ok) return
        if(!response.ok)
        {
            const type = response.headers.get('Content-Type') || ''
            let message = ''
            if(type.includes('application/json')) message = (await response.json()).error
            if(type.includes('text/plain')) message = (await response.text()).trim().slice(0, 160)
            throw new Error(message || '请求未完成，请重试')
        }
        return await response.json()
    }
    catch(error)
    {
        if(error.name === 'AbortError' || error instanceof TypeError) throw new Error('网络连接中断，请重试')
        throw error
    }
    finally { clearTimeout(timer) }
}

function gather(pc, signal)
{
    return new Promise((resolve, reject) =>
    {
        const finish = error =>
        {
            clearTimeout(timer)
            pc.removeEventListener('icegatheringstatechange', check)
            signal.removeEventListener('abort', cancel)
            if(error) reject(error)
            else resolve()
        }
        const check = () => { if(pc.iceGatheringState === 'complete') finish() }
        const cancel = () => finish(new Error('已取消语音连接'))
        const timer = setTimeout(() => finish(new Error('语音网络连接超时，请重试')), 8000)
        pc.addEventListener('icegatheringstatechange', check)
        signal.addEventListener('abort', cancel)
        if(signal.aborted) cancel()
        else check()
    })
}

function release(stream)
{
    for(const track of stream?.getTracks() || []) track.stop()
}

function closeServerCall(call)
{
    return request(call.session, voiceAPI + '/voice', { method: 'DELETE', callID: call.id }).catch(() => {})
}

export default class MapVoice
{
    constructor(world)
    {
        this.cars = world.sharedCars
        this.chat = world.mapChat
        this.channels = [{ id: 'public', name: '公共频道' }]
        this.online = []
        this.members = []
        this.incoming = new Map()

        this.toggle = button('map-voice-toggle', '频道语音', () => this.show(this.panel.hidden))
        this.toggle.setAttribute('aria-controls', 'map-voice-panel')
        this.chat.toolbar.append(this.toggle)
        this.panel = element('section', 'map-voice-panel')
        this.panel.id = 'map-voice-panel'
        this.panel.hidden = true
        this.panel.setAttribute('aria-label', '地图频道与语音')
        const header = element('header', 'map-voice-row')
        header.append(element('strong', '', '地图频道'), button('map-voice-close', '收起', () => this.show(false)))
        this.channel = element('select', 'map-voice-channel')
        this.channel.setAttribute('aria-label', '当前地图频道')
        this.channel.onchange = () => this.switchChannel(this.channel.value)
        this.name = element('input', 'map-voice-name')
        this.name.placeholder = '新频道名称'
        this.name.setAttribute('aria-label', '新频道名称')
        this.name.required = true
        const createForm = this.createForm = element('form', 'map-voice-row')
        this.create = element('button', 'map-voice-create', '创建并进入')
        this.create.type = 'submit'
        createForm.onsubmit = event => { event.preventDefault(); this.createChannel() }
        createForm.append(this.name, this.create)

        this.roster = element('p', 'map-voice-roster')
        const controls = element('div', 'map-voice-row')
        this.join = button('map-voice-join', '加入语音', () => this.joinCall())
        this.mute = button('map-voice-mute', '静音', () =>
        {
            const track = this.call?.mic?.getAudioTracks()[0]
            if(track) track.enabled = !track.enabled
            this.render()
        })
        this.leave = button('map-voice-leave', '退出语音', () => this.endCall())
        this.play = button('map-voice-play', '开启声音', async () =>
        {
            const call = this.call
            try
            {
                await Promise.all([...this.audio.children].map(node => node.play()))
                if(this.call === call) this.play.hidden = true
            }
            catch { if(this.call === call) this.notice('请允许浏览器播放声音后重试') }
        })
        this.play.hidden = true
        controls.append(this.join, this.mute, this.leave, this.play)
        const inviteRow = element('div', 'map-voice-row')
        this.target = element('select', 'map-voice-target')
        this.target.setAttribute('aria-label', '选择要邀请的在线车友')
        this.invite = button('map-voice-invite', '邀请语音', () => this.inviteDriver())
        inviteRow.append(this.target, this.invite)
        this.microphone = element('div', 'map-voice-microphone')
        this.microphone.hidden = true
        this.panel.append(header, this.channel, createForm, this.roster, controls, this.microphone, inviteRow)
        this.panel.onkeydown = event => { if(event.key === 'Escape' && !event.isComposing) this.show(false) }
        this.alerts = element('div', 'map-voice-incoming')
        this.flash = element('p', 'map-voice-notice')
        this.flash.setAttribute('role', 'status')
        this.audio = element('div', 'map-voice-audio')
        this.audio.hidden = true
        this.chat.root.insertBefore(this.panel, this.chat.toolbar)
        this.chat.root.insertBefore(this.alerts, this.chat.toolbar)
        this.chat.root.insertBefore(this.flash, this.chat.toolbar)
        this.chat.root.append(this.audio)
        this.onPageHide = () => this.clearAccepted()
        window.addEventListener('pagehide', this.onPageHide)
        this.renderChannels()
        this.renderTargets()
        this.render()
    }

    setPersonalMap(personal)
    {
        this.personal = personal
        this.channel.hidden = this.createForm.hidden = personal
        this.clearAccepted()
    }

    dispose()
    {
        window.removeEventListener('pagehide', this.onPageHide)
        this.clearAccepted()
        this.disconnected()
        for(const node of [this.toggle, this.panel, this.alerts, this.flash, this.audio]) node.remove()
    }

    show(open)
    {
        this.panel.hidden = !open
        if(open)
        {
            this.chat.releaseDriving()
            this.refreshChannels()
        }
        else document.activeElement?.blur?.()
        this.render()
    }

    notice(message)
    {
        clearTimeout(this.noticeTimer)
        this.flash.textContent = message
        if(message) this.noticeTimer = setTimeout(() => { this.flash.textContent = '' }, 6500)
    }

    render()
    {
        const call = this.call
        const joined = Boolean(call?.joined)
        const muted = joined && !call.mic.getAudioTracks()[0]?.enabled
        this.toggle.textContent = this.incoming.size ? '语音邀请' : joined ? (muted ? '已静音' : '通话中') : call ? '连接中' : '频道语音'
        this.toggle.dataset.active = String(Boolean(call) || this.incoming.size > 0)
        this.toggle.setAttribute('aria-expanded', String(!this.panel.hidden))
        this.channel.disabled = !this.session
        this.create.disabled = !this.session || this.creating === this.session
        this.join.hidden = !!call
        this.join.disabled = !this.ready || this.members.length >= 5
        this.leave.hidden = !call
        this.leave.textContent = joined ? '退出语音' : '取消连接'
        this.mute.hidden = !joined
        this.mute.textContent = muted ? '取消静音' : '静音'
        this.mute.setAttribute('aria-pressed', String(muted))
        this.invite.disabled = !this.ready || !this.target.value || this.members.length >= 5 || Boolean(this.inviting) || Boolean(call && !joined)
        this.roster.textContent = !this.ready ? '正在连接频道…' : '频道语音 ' + this.members.length + '/5' +
            (this.members.length ? ' · ' + this.members.map(user => user.nickname).join('、') : '')
    }

    renderChannels()
    {
        const channel = this.personal ? 'public' : this.cars.channel || 'public'
        const list = this.channels.some(item => item.id === channel) ? this.channels : [...this.channels, { id: channel, name: '当前频道' }]
        this.channel.replaceChildren(...list.map(item => new Option(item.name, item.id)))
        this.channel.value = channel
    }

    async refreshChannels()
    {
        const session = this.session
        if(!session || this.personal) return
        const revision = this.channelRevision = (this.channelRevision || 0) + 1
        try
        {
            const result = await request(session, channelAPI)
            if(this.session !== session || this.channelRevision !== revision) return
            this.channels = result
            this.renderChannels()
            this.renderTargets()
            this.render()
        }
        catch(error) { if(this.session === session && !this.panel.hidden) this.notice(error.message) }
    }

    async createChannel()
    {
        const name = this.name.value.trim()
        const session = this.session
        if(this.personal || !name || !session || this.creating === session) return
        if(Array.from(name).length > 32)
        {
            this.notice('频道名称最多 32 个字符')
            return
        }
        this.creating = session
        this.render()
        try
        {
            const created = await request(session, channelAPI, { method: 'POST', body: { name } })
            if(this.session !== session) return
            this.name.value = ''
            this.channels = [...this.channels.filter(item => item.id !== created.id), created]
            this.switchChannel(created.id)
        }
        catch(error) { if(this.session === session) this.notice(error.message) }
        finally { if(this.creating === session) this.creating = null; this.render() }
    }

    switchChannel(id)
    {
        this.clearAccepted()
        this.cars.switchChannel(id)
        this.renderChannels()
    }

    connected()
    {
        const { headers, profile } = this.cars
        const channel = this.personal ? 'public' : this.cars.channel || 'public'
        if(!headers || !profile || (this.session?.headers === headers && this.session.channel === channel && this.session.mapId === this.cars.mapId && this.session.id === profile.id)) return
        this.disconnected()
        this.session = { headers, channel, mapId: this.cars.mapId, id: profile.id }
        this.renderChannels()
        this.render()
        this.connectSocket(this.session)
    }

    disconnected()
    {
        clearTimeout(this.retry)
        const socket = this.socket
        this.socket = null
        socket?.close()
        this.session = null
        this.clearRoom()
        this.notice('')
    }

    clearRoom()
    {
        this.ready = false
        this.online = []
        this.members = []
        this.inviting = null
        for(const id of this.incoming.keys()) this.dismiss(id)
        this.endCall()
        this.renderTargets()
        this.render()
    }

    connectSocket(session)
    {
        if(this.session !== session) return
        const url = new URL(voiceAPI + '/ws', location.href)
        url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
        url.search = roomQuery(session)
        const ws = new WebSocket(url, ['map-voice', session.headers.Authorization.slice(7)])
        this.socket = ws
        ws.onmessage = ({ data }) =>
        {
            if(this.socket !== ws) return
            let message
            try { message = JSON.parse(data) } catch { return }
            switch(message.type)
            {
                case 'ready':
                    this.ready = true
                    this.refreshChannels()
                    if(this.accepted?.channel_id === session.channel) this.finishAccept(this.accepted)
                    break
                case 'channels_changed': this.refreshChannels(); break
                case 'online':
                    this.online = message.users || []
                    this.renderTargets()
                    // Joining a newly created channel broadcasts presence to all maps.
                    if(!this.panel.hidden && this.online.some(user => !this.channels.some(item => item.id === user.channel_id)))
                        this.refreshChannels()
                    break
                case 'voice':
                    this.members = message.members || []
                    this.call?.checkConnected?.()
                    this.renderTargets()
                    break
                case 'voice_invite': this.receiveInvite(message); break
                case 'voice_invite_end':
                    this.dismiss(message.invite_id)
                    if(this.accepted?.invite_id === message.invite_id && message.reason !== 'accept') this.clearAccepted()
                    if(this.call?.inviteID === message.invite_id && message.reason !== 'accept' && !this.call.joined)
                    {
                        this.endCall()
                        this.notice('语音邀请已结束')
                    }
                    break
                case 'voice_invite_reply': this.notice(message.user.nickname + (replies[message.action] || '未加入语音')); break
            }
            this.render()
        }
        ws.onclose = () =>
        {
            if(this.socket !== ws) return
            this.socket = null
            const inCall = Boolean(this.call)
            this.clearRoom()
            if(inCall) this.notice('语音连接中断，请在频道重连后重新加入')
            this.retry = setTimeout(() => this.connectSocket(session), 2000)
        }
    }

    renderTargets()
    {
        const previous = this.target.value
        const inVoice = new Set(this.members.map(user => user.id))
        const available = this.online.filter(user => user.id !== this.session?.id && !inVoice.has(user.id))
        const options = available.map(user =>
        {
            const channel = this.channels.find(item => item.id === user.channel_id)
            return new Option(user.nickname + (user.channel_id === this.session?.channel ? '' : ' · ' + (channel?.name || '其他频道')), user.id)
        })
        this.target.replaceChildren(...(options.length ? options : [new Option('暂无可邀请的车友', '')]))
        if(available.some(user => user.id === previous)) this.target.value = previous
        this.target.disabled = !available.length
    }

    async inviteDriver()
    {
        const target = this.target.value
        const session = this.session
        if(!target || !session || !this.ready || this.inviting) return
        this.inviting = session
        this.render()
        try
        {
            if(!this.call?.joined && !(await this.joinCall())) return
            if(this.session !== session || !this.call?.joined) return
            const result = await request(session, voiceAPI + '/voice-invite', {
                method: 'POST', body: { invite_id: crypto.randomUUID(), targets: [target] }
            })
            if(this.session === session)
                this.notice(result.invited?.length ? '已邀请' + result.invited[0].nickname + '，等待应答' : '对方已在语音中、正在响铃或已离线')
        }
        catch(error) { if(this.session === session) this.notice(error.message) }
        finally { if(this.inviting === session) this.inviting = null; this.render() }
    }

    receiveInvite(data)
    {
        if(this.incoming.has(data.invite_id) || !data.from || data.from.id === this.session.id) return
        const card = element('section', 'map-voice-card')
        card.setAttribute('role', 'alert')
        const channel = this.channels.find(item => item.id === data.channel_id)
        const copy = data.from.nickname + ' 邀请你加入' + (channel ? '「' + channel.name + '」' : '频道') + '语音'
        const actions = element('div', 'map-voice-row')
        const accept = button('', data.channel_id === this.session.channel ? '接受' : '切换频道并接受', () => this.accept(data))
        accept.dataset.action = 'accept'
        const decline = button('', '拒绝', () =>
        {
            this.dismiss(data.invite_id)
            this.reply(data, 'decline')
        })
        decline.dataset.action = 'decline'
        actions.append(accept, decline)
        card.append(element('strong', '', copy), actions)
        this.alerts.append(card)
        const timer = setTimeout(() => this.dismiss(data.invite_id), (data.expires_in || 30) * 1000)
        this.incoming.set(data.invite_id, { card, timer })
    }

    dismiss(id)
    {
        const entry = this.incoming.get(id)
        if(!entry) return
        clearTimeout(entry.timer)
        entry.card.remove()
        this.incoming.delete(id)
        this.render()
    }

    reply(data, action)
    {
        const session = this.session
        if(!session) return
        request(session, voiceAPI + '/voice-invite/reply', { method: 'POST', body: { invite_id: data.invite_id, action } })
            .catch(error => { if(this.session === session) this.notice(error.message) })
    }

    clearAccepted()
    {
        clearTimeout(this.acceptTimer)
        this.accepted = null
    }

    accept(data)
    {
        if(!this.incoming.has(data.invite_id)) return
        this.dismiss(data.invite_id)
        this.clearAccepted()
        this.accepted = data
        if(data.channel_id === this.session.channel) this.finishAccept(data)
        else
        {
            // Keep the accepted invitation through SharedCars' leave/join cycle.
            this.acceptTimer = setTimeout(() =>
            {
                this.clearAccepted()
                this.notice('频道连接超时，请重新加入语音')
                this.reply(data, 'failed')
            }, 12000)
            this.cars.switchChannel(data.channel_id)
        }
    }

    async finishAccept(data)
    {
        this.clearAccepted()
        const session = this.session
        if(this.call?.joined) return
        if(!(await this.joinCall(data.invite_id)) && this.session === session) this.reply(data, 'failed')
    }

    endCall()
    {
        const call = this.call
        this.call = null
        if(call)
        {
            clearTimeout(call.timer)
            call.controller.abort()
            if(call.pc)
            {
                call.pc.ontrack = call.pc.onconnectionstatechange = null
                call.pc.close()
            }
            call.detachMicrophone?.()
            release(call.mic)
            if(call.posted) closeServerCall(call)
        }
        this.audio.replaceChildren()
        this.play.hidden = true
        this.render()
    }

    async joinCall(inviteID)
    {
        if(!this.ready || this.call) return false
        const session = this.session
        if(!navigator.mediaDevices?.getUserMedia || !window.RTCPeerConnection)
        {
            this.notice('当前浏览器无法使用麦克风或网页语音，请用系统浏览器通过 HTTPS 打开')
            return false
        }
        const call = { session, controller: new AbortController(), id: crypto.randomUUID(), inviteID }
        this.call = call
        this.render()
        try
        {
            const mic = await openCallMicrophone()
            if(this.call !== call) { release(mic); return false }
            call.mic = mic
            const pc = call.pc = new RTCPeerConnection({ iceServers: [] })
            const track = mic.getAudioTracks()[0]
            const uplink = pc.addTransceiver(track, { direction: 'sendonly', streams: [mic] })
            for(let i = 0; i < 4; i++) pc.addTransceiver('audio', { direction: 'recvonly' })
            pc.ontrack = ({ track }) =>
            {
                if(track.kind !== 'audio' || this.call !== call) return
                const node = document.createElement('audio')
                node.autoplay = true
                node.playsInline = true
                node.srcObject = new MediaStream([track])
                this.audio.append(node)
                node.play().catch(() => { if(this.call === call) this.play.hidden = false })
            }
            pc.onconnectionstatechange = () =>
            {
                if(this.call !== call) return
                call.checkConnected?.()
                if(['failed', 'disconnected', 'closed'].includes(pc.connectionState))
                {
                    this.endCall()
                    this.notice('语音连接中断，请重新加入')
                }
            }
            await pc.setLocalDescription(await pc.createOffer())
            await gather(pc, call.controller.signal)
            if(this.call !== call) return false
            call.posted = true
            const answer = await request(session, voiceAPI + '/voice', {
                method: 'POST', body: { call_id: call.id, offer: pc.localDescription }
            })
            // If leave raced the POST, release this exact server call again after its creation.
            if(this.call !== call) { await closeServerCall(call); return false }
            await pc.setRemoteDescription(answer)
            if(this.call !== call) return false
            // A successful offer reserves a slot. Wait for both the media connection
            // and the server roster before showing the live call or ringing another driver.
            await new Promise((resolve, reject) =>
            {
                const cancel = () => reject(new Error('已取消语音连接'))
                call.checkConnected = () =>
                {
                    if(pc.connectionState === 'connected' && this.members.some(user => user.id === session.id))
                    {
                        clearTimeout(call.timer)
                        call.controller.signal.removeEventListener('abort', cancel)
                        call.checkConnected = null
                        resolve()
                    }
                }
                call.timer = setTimeout(() => reject(new Error('语音连接超时，请检查网络后重试')), 15000)
                call.controller.signal.addEventListener('abort', cancel, { once: true })
                call.checkConnected()
            })
            if(this.call !== call) return false
            call.detachMicrophone = attachCallMicrophone(this.microphone, uplink.sender, mic,
                stream => { call.mic = stream; this.render() }, message => this.notice(message))
            call.joined = true
            this.render()
            return true
        }
        catch(error)
        {
            if(this.call === call)
            {
                this.endCall()
                const reasons = { NotAllowedError: '请允许浏览器使用麦克风后重试', NotFoundError: '没有找到麦克风，请连接后重试', NotReadableError: '麦克风被占用或不可用' }
                this.notice(reasons[error.name] || error.message || '无法加入语音')
            }
            return false
        }
    }
}
