import TrailLink from './TrailLink.js'
import {stickers} from '../javascript/World/mapStickers.js'

const main=document.querySelector('main')
document.title='云脊越野赛 · 山顶冲刺'
document.body.classList.add('rc','mountain')
const mode=document.querySelector('[data-mode]')
mode.href='/race/?mode=rc';mode.textContent='单人练车'
main.innerHTML=`
<section class="rc-stage"><canvas aria-label="山脚至山顶的越野赛道与同场车辆"></canvas>
<div class="rc-top"><div><h1>云脊越野赛</h1><span id="region">山脚营地</span></div><strong id="clock">04:45</strong></div>
<div class="trail-tools" hidden><div class="trail-items"><button data-slot="0"></button><button data-slot="1"></button><button id="beep">鸣笛 H</button><button id="emote">表情 Y</button></div><div id="sticker-picker" hidden></div><small id="effect"></small></div>
<div class="rc-dash"><span>里程 <b id="meters">0</b> / 930 m</span><span><b id="speed">0</b> km/h</span></div></section>
<section class="trail-panel"><div><h2 id="phase">正在进入地图频道…</h2><p id="guide">从同频道车手中邀请 1–7 人，一起从山脚冲向山顶。两处断桥前有起跳坡，落入沟底可沿碎石坡回到主路。</p>
<p id="input-help">↑ 油门 · ↓ 刹车或倒车 · ← → 转向，Shift 加速，空格刹车，H 鸣笛弹跳，R 救援。Xbox 左摇杆转向，RT / LT 油门和刹车，RB 加速，X 救援。1 / 2 或十字键左右用道具，Y 打开表情，按 1–5 发送；手柄用十字键选表情，A 确认或鸣笛。</p>
<p role="status" id="notice"></p><div id="lobby" hidden><h3>当前频道在线车手</h3><div id="roster"></div><button id="launch" disabled>发车（至少 2 人）</button></div>
<button id="retry" hidden>重新连接</button></div>
<div class="trail-standings"><h3>同场车手</h3><ol></ol></div></section>
<div class="rc-touch"><div><button data-key="ArrowLeft">◀</button><button data-key="ArrowRight">▶</button></div><div><button data-key="ArrowDown">刹车</button><button data-key="ArrowUp">油门</button><button id="rescue">救援</button></div></div>`
const $=selector=>main.querySelector(selector)
const keys=new Set(), invited=new Map()
let club,packet,scene,room='',closed=false,queue=Promise.resolve(),stopInvites
const flight=parent!==window && new URLSearchParams(location.search).get('embed')==='flight'
let link,received=0,nextDrive=0,nextUI=0,last=0,previousX=false
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms))
async function setup(){
    $('#retry').hidden=true
    if(parent===window){
        $('#phase').textContent='请从地图频道进入越野赛'
        const enter=document.createElement('a');enter.href='/?mountain=1';enter.textContent='进入地图发车区';$('#notice').replaceChildren(enter);return
    }
    try{
        if(flight) {
            const race=window.frameElement?.flightRace
            if(!race?.ready)throw Error('正在连接飞行频道，请稍后重试')
            const {flightMountainClub}=await import('./flightMountain.js')
            club=flightMountainClub(race)
            $('#guide').textContent='邀请同一飞行场的好友进入山地越野岛，在发车区接受邀请后一起冲向山顶。'
        } else {
            // The shortcut is also available before the visitor has clicked the world's start pad.
            const until=performance.now()+60000
            while(!closed && !parent.application?.world?.sharedCars?.profile){
                const world=parent.application?.world
                if(!world?.sharedCars && world?.startingScreen?.area.active)world.startingScreen.area.interact()
                if(performance.now()>until)throw Error('地图频道连接超时，请重试')
                await delay(150)
            }
            if(closed)return
            club=parent.application.world.mountainClub
        }
        const data=club.ticket || await club.request('open')
        club.ticket=null;room=data.room.ID
        if(closed){await club.request('leave',{room},true);return}
        scene=await club.createScene($('canvas'),data.route,data.gaps)
        if(closed){scene.dispose();return}
        connectRace(data)
        if(flight) {
            const {watchRaceInvites}=await import('./flightMountain.js')
            stopInvites=watchRaceInvites($('#lobby'),club,()=>club.waitingAlone,connectRace)
        }
        $('#notice').textContent=''
        requestAnimationFrame(frame)
    }catch(e){$('#phase').textContent='发车区暂不可用';$('#notice').textContent=e.message;$('#retry').hidden=false}
}
function connectRace(data){
    link?.stop()
    room=data.room.ID;packet=null;invited.clear()
    update(data)
    link=new TrailLink(club.cars,room,frame=>{
        update(frame)
        if(frame.notice)$('#notice').textContent=frame.notice
    },message=>{if(message || $('#notice').textContent.startsWith('比赛连接中断'))$('#notice').textContent=message})
}
$('#retry').onclick=setup
function update(data){
    if(packet && data.now<packet.now)return
    packet=data;received=performance.now();nextUI=0
    club.waitingAlone=!data.room.Start && data.room.Cars.length===1
}
function action(type,fields={}){
    const next=queue.then(async()=>{
        if(closed)return
        const data=await club.request(type,{room,...fields})
        if(!closed)update(data)
    })
    queue=next.catch(e=>{if(!closed)$('#notice').textContent=e.message})
    return next
}
function play(action,fields={}){
    if(!packet?.room.Start || packet.room.Done)return
    if(!link?.send({action,...fields}))$('#notice').textContent='比赛连接中断，正在重连…'
}
function rescue(){play('recover')}
function use(slot){
    const item=packet?.room.Cars.find(p=>p.id===packet.me)?.Slots[slot]
    if(item?.ID)play('use',{slot,item:item.ID})
}
for(const btn of main.querySelectorAll('[data-slot]'))btn.onclick=()=>use(Number(btn.dataset.slot))
$('#beep').onclick=()=>play('horn')
let selection=0
const picker=$('#sticker-picker')
function selectSticker(index){
    selection=(index+stickers.length)%stickers.length
    Array.from(picker.children).forEach((b,i)=>b.classList.toggle('selected',i===selection))
}
function togglePicker(){
    if(!packet?.room.Start || packet.room.Done)return
    picker.hidden=!picker.hidden;selectSticker(selection)
}
function emote(index){
    play('sticker',{sticker:stickers[index].key});picker.hidden=true
}
stickers.forEach(({name,image},i)=>{
    const btn=document.createElement('button'),img=document.createElement('img')
    img.src=image;img.alt=name;btn.title=(i+1)+' · '+name
    btn.append(img);btn.onclick=()=>emote(i);picker.append(btn)
})
$('#emote').onclick=togglePicker
$('#launch').onclick=()=>{ $('#launch').disabled=true;action('start').catch(()=>{}) }
$('#rescue').onclick=rescue
window.addEventListener('keydown',e=>{
    if(['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','KeyW','KeyA','KeyS','KeyD','ShiftLeft','ShiftRight','Space','ControlLeft','ControlRight'].includes(e.code)){
        e.preventDefault();keys.add(e.code)
    }
    if(e.repeat)return
    if(e.code==='KeyH')play('horn')
    if(e.code==='KeyY')togglePicker()
    if(/^Digit[1-5]$/.test(e.code)){
        const i=Number(e.code.slice(5))-1
        if(!picker.hidden)emote(i)
        else if(i<2)use(i)
    }
    if(e.code==='KeyR' && !e.repeat)rescue()
})
window.addEventListener('keyup',e=>keys.delete(e.code))
window.addEventListener('blur',()=>keys.clear())
document.addEventListener('visibilitychange',()=>keys.clear())
for(const btn of main.querySelectorAll('[data-key]')){
    btn.onpointerdown=e=>{e.preventDefault();btn.setPointerCapture(e.pointerId);keys.add(btn.dataset.key)}
    btn.onlostpointercapture=()=>keys.delete(btn.dataset.key)
}
const previousButtons=new Map()
function input(){
    let pad
    try{if(document.hasFocus()&&!document.hidden)pad=Array.from(navigator.getGamepads?.()??[]).find(p=>p?.connected && p.mapping==='standard')}catch{}
    const x=Boolean(pad?.buttons[2]?.pressed)
    if(x && !previousX)rescue()
    previousX=x
    for(const n of [0,3,14,15]){
        const down=Boolean(pad?.buttons[n]?.pressed)
        if(down && !previousButtons.get(n)){
            if(n===3)togglePicker()
            else if(n===0){if(picker.hidden)play('horn');else emote(selection)}
            else if(picker.hidden)use(n===14?0:1)
            else selectSticker(selection+(n===14?-1:1))
        }
        previousButtons.set(n,down)
    }
    const held=(a,b)=>Number(keys.has(a)||keys.has(b)),axis=pad?.axes[0]||0
    return {
        boost:Boolean(held('ShiftLeft','ShiftRight') || pad?.buttons[5]?.pressed),
        park:keys.has('Space') || keys.has('ControlLeft') || keys.has('ControlRight') || Boolean(pad?.buttons[1]?.pressed),
        gas:Math.max(held('ArrowUp','KeyW'),pad?.buttons[7]?.value||0),
        brake:Math.max(held('ArrowDown','KeyS'),pad?.buttons[6]?.value||0),
        steer:held('ArrowLeft','KeyA')-held('ArrowRight','KeyD') || (Math.abs(axis)>.13?-axis:0)
    }
}
const horns=new Map()
let rosterKey='',rankKey=''
function roster(players){
    const candidates=club.world.mapOverview.players.filter(p=>!players.some(driver=>p.id===driver.id))
    const rows=candidates.map(p=>[p.id,p.name,(invited.get(p.id)||0)>Date.now()])
    const signature=JSON.stringify(rows)
    if(rosterKey===signature)return
    rosterKey=signature
    const nodes=rows.map(([id,name,pending])=>{
        const row=document.createElement('div'),driver=document.createElement('span'),button=document.createElement('button')
        driver.textContent=name;button.textContent=pending?'已邀请':'邀请越野赛';button.disabled=pending
        button.onclick=async()=>{
            button.disabled=true
            try{await action('invite',{target:id});invited.set(id,Date.now()+60000);$('#notice').textContent='已邀请 '+name}
            catch{button.disabled=false}
            rosterKey=''
        }
        row.append(driver,button);return row
    })
    $('#roster').replaceChildren(...nodes)
    if(!nodes.length)$('#roster').textContent='暂无其他可邀请车手。好友进入同一地图频道后会出现在这里。'
}
function hud(now){
    const r=packet.room,p=r.Cars.find(p=>p.id===packet.me)
    if(r.Start && $('#notice').textContent.startsWith('已邀请'))$('#notice').textContent=''
    $('#guide').hidden=Boolean(r.Start)
    $('.trail-tools').hidden=!r.Start || r.Done || Boolean(p.Finish)
    for(const button of main.querySelectorAll('[data-slot]')){
        const i=Number(button.dataset.slot),item=p.Slots[i]
        button.textContent=(i+1)+' · '+({nitro:'氮气',oil:'油渍'}[item.Kind]||'空槽')
        button.disabled=!item.ID || now<r.Start
    }
    $('#effect').textContent=p.SlipUntil>now?'轮胎打滑':p.NitroUntil>now?'氮气加速':now-p.BumpAt<450?'车身碰撞':''
    const remaining=Math.max(0,Math.ceil((r.End-Math.max(r.Start,now))/1000))
    const seconds=r.Start?remaining:285
    $('#clock').textContent=String(Math.floor(seconds/60)).padStart(2,'0')+':'+String(seconds%60).padStart(2,'0')
    $('#phase').textContent=r.Done?'比赛结束':p.Finish?'已冲线':!r.Start?'发车区 · '+r.Cars.length+' / 8':now<r.Start?'准备发车 · '+Math.ceil((r.Start-now)/1000) :'山顶冲刺'
    $('#meters').textContent=Math.max(0,Math.floor(p.S));$('#speed').textContent=Math.round(Math.abs(p.Speed)*3.6)
    $('#region').textContent=p.Air?'腾空':p.Low?'沟底便道':p.S<150?'山脚松林':p.S<320?'红岩发卡弯':p.S<392?'断桥峡谷':p.S<630?'盘山林道':p.S<715?'双峰飞跃':'山脊终段'
    $('#lobby').hidden=Boolean(r.Start)||r.Host!==p.id
    if(!$('#lobby').hidden){roster(r.Cars);$('#launch').disabled=r.Cars.length<2;$('#launch').textContent=r.Cars.length<2?'发车（至少 2 人）':'全员发车'}
    const ranked=[...r.Cars].sort((a,b)=>(b.S-a.S)||(a.Finish-b.Finish))
    const rows=ranked.map((q,i)=>[i+1,q.name+(q.id===packet.me?'（我）':''),q.Finish?((q.Finish-r.Start)/1000).toFixed(1)+' 秒':q.Left?'已退出':r.Start?Math.max(0,Math.floor(q.S))+' m':q.id===r.Host?'房主':'就位'])
    const signature=JSON.stringify(rows)
    if(rankKey!==signature){rankKey=signature;$('ol').replaceChildren(...rows.map(([i,name,score])=>{
        const li=document.createElement('li'),b=document.createElement('b');li.append(i+'. '+name);b.textContent=score;li.append(b);return li
    }))}
}
function frame(t){
    if(closed)return
    const dt=Math.min(.1,Math.max(.001,(t-last)/1000));last=t
    const now=packet.now+t-received,controls=input(),r=packet.room
    if(r.Start && now>=r.Start && !r.Done && t>=nextDrive){
        nextDrive=t+90;link?.send({action:'drive',input:controls})
    }
    const mine=r.Cars.find(p=>p.id===packet.me)
    club.engine={speed:mine.Speed*.012,acceleration:controls.gas*(controls.boost?1:.5)}
    for(const p of r.Cars){
        if(p.HornAt && p.HornAt!==horns.get(p.id) && now-p.HornAt<1000)club.world.sounds.play('carHorn1')
        horns.set(p.id,p.HornAt)
    }
    scene.draw(packet,dt)
    if(t>=nextUI){nextUI=t+150;hud(now)}
    requestAnimationFrame(frame)
}
window.addEventListener('pagehide',()=>{
    closed=true;stopInvites?.();link?.stop();scene?.dispose()
    if(club){club.waitingAlone=false;club.engine=null}
    if(club && room)club.request('leave',{room},true).catch(()=>{})
})
setup()
