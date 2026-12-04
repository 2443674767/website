// World frames have no request IDs. Keep one outstanding input and discard the
// socket on timeout so a delayed frame can never acknowledge the next input.
export default class WorldSocket
{
    constructor(channel, token, mapId = 'default')
    {
        this.url = new URL('/api/world/ws', location.href)
        this.url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
        if(mapId === 'default') this.url.searchParams.set('channel_id', channel)
        else this.url.searchParams.set('map_id', mapId)
        this.token = token
    }

    get connected() { return this.socket?.readyState === WebSocket.OPEN }

    request(state)
    {
        if(this.pending) return Promise.reject(new Error('地图同步请求仍在处理中'))
        return new Promise((resolve, reject) =>
        {
            const data = JSON.stringify(state)
            this.pending = { resolve, reject }
            this.timeout = setTimeout(() => this.close(new Error('地图同步超时')), 8000)
            try
            {
                if(this.connected) { this.socket.send(data); return }
                const socket = new WebSocket(this.url, ['map-world', this.token])
                this.socket = socket
                socket.onopen = () =>
                {
                    if(socket !== this.socket) return
                    if(socket.protocol !== 'map-world') { this.close(new Error('地图连接协议无效')); return }
                    try { socket.send(data) } catch(error) { this.close(error) }
                }
                socket.onmessage = event =>
                {
                    if(socket !== this.socket || !this.pending) return
                    let frame
                    try { frame = JSON.parse(event.data) }
                    catch { this.close(new Error('地图响应格式无效')); return }
                    const pending = this.pending
                    this.pending = null
                    clearTimeout(this.timeout)
                    pending.resolve(frame)
                }
                socket.onerror = socket.onclose = () =>
                {
                    if(socket === this.socket) this.close()
                }
            }
            catch(error) { this.close(error) }
        })
    }

    close(error = new Error('地图连接已断开'))
    {
        const socket = this.socket
        this.socket = null
        if(socket)
        {
            socket.onopen = socket.onmessage = socket.onclose = socket.onerror = null
            socket.close()
        }
        clearTimeout(this.timeout)
        this.pending?.reject(error)
        this.pending = null
    }
}
