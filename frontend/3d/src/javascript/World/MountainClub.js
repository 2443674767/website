import {openMountainRace,raceIsOpen} from '../raceOverlay.js'

export default class MountainClub {
    constructor(world) {
        this.world=world
        this.cars=world.sharedCars
        this.notice=document.createElement('dialog')
        this.notice.className='trail-invitation'
        this.notice.setAttribute('aria-label','越野赛邀请')
        this.notice.innerHTML='<h2>越野赛邀请</h2><p></p><button>加入</button> <button>稍后</button>'
        document.body.append(this.notice)
        const [join,decline]=this.notice.querySelectorAll('button')
        join.onclick=async()=>{
            const invite=this.invite
            join.disabled=true
            try {
                const packet=await this.request('join',{room:invite.room})
                this.ticket=packet
                this.notice.close()
                openMountainRace(true)
            } catch(e){this.notice.querySelector('p').textContent=e.message}
            finally{join.disabled=false}
        }
        decline.onclick=()=>this.dismiss()
        this.notice.oncancel=e=>{e.preventDefault();this.dismiss()}
        this.notice.onkeydown=this.notice.onkeyup=e=>e.stopPropagation()
        let next=0,reading=false
        world.time.on('tick',async()=>{
            if(this.engine && raceIsOpen()){
                world.sounds.engine.speed=this.engine.speed
                world.sounds.engine.acceleration=this.engine.acceleration
            }
            if(document.hidden || reading || performance.now()<next)return
            next=performance.now()+1800
            if(this.cars.mapId !== 'default' || !this.cars.profile || (raceIsOpen() && !this.waitingAlone)){this.notice.close();return}
            reading=true
            try {
                const invites=await this.request('inbox')
                if(raceIsOpen() && !this.waitingAlone)return
                const invite=invites?.[0]
                if(!invite){this.notice.close();return}
                this.invite=invite
                this.notice.querySelector('p').textContent=invite.name+' 邀请你参加云脊越野赛。'
                if(!this.notice.open){world.controls.releaseActions();this.notice.showModal()}
            }catch{this.notice.close()}
            finally{reading=false}
        })
    }
    async createScene(canvas,route,gaps) {
        // Build the renderer in the same JS realm as the map meshes and their GPU buffers.
        const {mountainScene}=await import('../../race/mountainScene.js')
        return mountainScene(canvas,route,gaps,this.cars)
    }
    dismiss(){
        this.request('decline',{room:this.invite.room}).catch(()=>{})
        this.notice.close()
    }
    async request(action,fields={},keepalive=false){
        if(this.cars.mapId !== 'default')throw Error('请在默认地图参加越野赛')
        const channel=this.cars.channel,headers=this.cars.headers
        if(!headers || !this.cars.profile)throw Error('正在连接地图频道')
        const res=await fetch(this.cars.channelURL('/api/world/mountain'),{
            method:'POST',headers,body:JSON.stringify({action,...fields}),keepalive,signal:AbortSignal.timeout(4500)
        })
        if(!res.ok)throw Error((await res.text()).trim())
        if(channel!==this.cars.channel || headers!==this.cars.headers)throw Error('已切换地图频道')
        return res.json()
    }
}
