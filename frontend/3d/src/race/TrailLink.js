// Reconnect by reading a fresh authoritative snapshot. Never replay a use-item
// command: the server may already have spent it before the connection dropped.
export default class TrailLink {
    constructor(cars,room,onFrame,onStatus) {
        this.url=new URL(cars.channelURL('/api/world/ws',{trail_room:room}),location.origin)
        this.url.protocol=location.protocol==='https:'?'wss:':'ws:'
        this.token=cars.token
        this.onFrame=onFrame
        this.onStatus=onStatus
        this.backoff=300
        this.connect()
    }
    connect(){
        const ws=new WebSocket(this.url,['map-world',this.token])
        this.ws=ws
        const watchdog=()=>{
            clearTimeout(this.timeout)
            this.timeout=setTimeout(()=>ws.close(),8000)
        }
        watchdog()
        ws.onmessage=event=>{
            if(this.ws!==ws)return
            let frame
            try{frame=JSON.parse(event.data)}catch{ws.close();return}
            watchdog();this.backoff=300
            this.onStatus('')
            this.onFrame(frame)
            if(frame.room.Done)this.stop()
        }
        ws.onclose=()=>{
            if(this.ws!==ws)return
            this.ws=null
            clearTimeout(this.timeout)
            this.onStatus('比赛连接中断，正在重连…')
            this.retry=setTimeout(()=>this.connect(),this.backoff)
            this.backoff=Math.min(4000,this.backoff*2)
        }
    }
    send(command){
        if(this.ws?.readyState!==WebSocket.OPEN || this.ws.bufferedAmount>16384)return false
        this.ws.send(JSON.stringify(command))
        return true
    }
    stop(){
        clearTimeout(this.retry);clearTimeout(this.timeout)
        const ws=this.ws;this.ws=null
        ws?.close()
    }
}
