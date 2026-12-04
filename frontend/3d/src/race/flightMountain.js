import * as T from 'three'
import {carBody,bindBody} from '../garage/model.js'
import {mountainScene} from './mountainScene.js'

const paint = {blue:'#4986af',red:'#b94e49',green:'#70934e',orange:'#d98542',purple:'#9978b3',emeraldGreen:'#4e9e8c',yellow:'#d8b653',beige:'#c5b697'}

async function mountainCar(player, local) {
    const root=new T.Group(), chassis=new T.Group(), wheels=[]
    root.add(chassis)
    chassis.position.z=-.72
    chassis.scale.setScalar(1.65)
    const original=carBody({model:'traveller',body:paint[player.body]||paint.blue,roof:'#efe9d9'})
    chassis.add(original)
    const unbind=local && bindBody(chassis,[original],()=>{})
    const geometry=new T.CylinderGeometry(.33,.33,.24,16)
    const material=new T.MeshStandardMaterial({color:0x343b3b})
    for(const x of [-.97,1.03]) for(const y of [-.8,.8]) {
        const tire=new T.Mesh(geometry,material)
        tire.position.set(x,y,-.37)
        root.add(tire)
        wheels.push({tire})
    }
    return {root,wheels,dispose(){
        if(unbind) unbind()
        original.traverse(p=>{p.geometry?.dispose();p.material?.dispose()})
        geometry.dispose();material.dispose()
    }}
}

export function flightMountainClub(race) {
    const sound=new Audio('/sounds/car-horns/car-horn-1.mp3')
    const cars={token:race.token,channelURL:(...args)=>race.channelURL(...args),mountainCar}
    return {
        cars,
        request:(...args)=>race.request(...args),
        createScene:(canvas,route,gaps)=>mountainScene(canvas,route,gaps,cars),
        world:{
            mapOverview:{get players(){return race.players}},
            sounds:{play(){sound.currentTime=0;sound.play().catch(()=>{})}}
        }
    }
}

// Only pilots at the mountain lobby can accept a race invitation.
export function watchRaceInvites(host,club,canJoin,join) {
    const row=document.createElement('div'), status=document.createElement('span'), button=document.createElement('button')
    button.type='button';button.textContent='加入比赛'
    row.append(status,button);row.hidden=true;host.prepend(row)
    let reading=false,closed=false,invitation
    async function read() {
        if(closed || reading || !canJoin()) {row.hidden=true;return}
        reading=true
        try {
            const invites=await club.request('inbox')
            invitation=invites?.[0]
            row.hidden=closed || !invitation || !canJoin()
            if(!row.hidden) status.textContent=invitation.name+' 邀请你参加越野赛。 '
        }catch{row.hidden=true}
        finally{reading=false}
    }
    button.onclick=async()=>{
        if(!invitation || reading || !canJoin())return
        reading=true;button.disabled=true
        try {
            const data=await club.request('join',{room:invitation.room})
            if(closed){await club.request('leave',{room:data.room.ID},true);return}
            join(data);row.hidden=true
        }catch(e){status.textContent=e.message}
        finally{reading=false;button.disabled=false}
    }
    const timer=setInterval(read,1700)
    read()
    return ()=>{closed=true;clearInterval(timer);row.remove()}
}
