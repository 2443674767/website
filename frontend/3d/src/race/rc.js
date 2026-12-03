import {drive, length, newCar, recover} from './rcTrack.js'
import {makeScene} from './rcScene.js'

document.title='雷速登遥控赛车 · 3D 计时赛'
document.body.classList.add('rc')
const modeLink=document.querySelector('[data-mode]')
modeLink.href='/race/'
modeLink.textContent='好友环赛'
const main=document.querySelector('main')
main.innerHTML=`
<section class="rc-stage">
    <canvas aria-label="遥控赛车三维赛道，摄像机跟随车尾"></canvas>
    <div class="rc-top"><div><h1>雷速登遥控赛车</h1><span>三圈计时赛</span></div><strong id="remaining">02:00</strong></div>
    <div class="rc-dash"><span>圈数 <b id="lap">1 / 3</b></span><span>时速 <b id="speed">0</b> km/h</span></div>
</section>
<section class="rc-console">
    <div><h2 id="phase" role="status">准备发车</h2>
        <p>↑ 加速，↓ 刹车或倒车，← → 转向。沿赛道依次过门，卡住时按 R 回到检查点。</p>
        <p id="pad">Xbox 手柄按任意键连接。左摇杆转向，RT 加速，LT 刹车或倒车，X 回到检查点。</p>
    </div>
    <div class="rc-actions"><button id="start">开始计时</button><button id="reset" hidden>回到检查点</button></div>
</section>
<div class="rc-touch" aria-label="触屏驾驶"><div><button data-key="ArrowLeft" aria-label="向左转">◀</button><button data-key="ArrowRight" aria-label="向右转">▶</button></div><div><button data-key="ArrowDown">刹车</button><button data-key="ArrowUp">油门</button></div></div>`

const $=selector=>main.querySelector(selector)
const car=newCar(), keys=new Set()
let paint
try {paint=makeScene($('canvas'))}
catch {
    $('#phase').textContent='无法启动 3D 场景，请启用浏览器硬件加速后重试'
    $('#start').disabled=true
}
let phase='ready',started=0,previous=0,snap=true,lastA=false,lastX=false,padSeen=false
let finishTime=0,nextHud=0
const limit=120000
function start(){
    Object.assign(car,newCar())
    phase='running';started=performance.now();snap=true;nextHud=0
    $('#phase').textContent='计时中'
    $('#start').hidden=true;$('#reset').hidden=false
}
function restore(){
    if(phase!=='running')return
    recover(car);snap=true
}
function end(finished,elapsed){
    phase='ended';finishTime=elapsed;nextHud=0
    car.speed=0
    $('#phase').textContent=finished?'三圈完赛 · '+(elapsed/1000).toFixed(2)+' 秒':'时间到 · 完成 '+Math.max(0,Math.floor(car.progress/length))+' 圈'
    $('#start').textContent='再跑一场';$('#start').hidden=false;$('#reset').hidden=true
}
$('#start').onclick=start
$('#reset').onclick=restore
const drivingKeys=['ArrowUp','ArrowDown','ArrowLeft','ArrowRight','KeyW','KeyS','KeyA','KeyD']
window.addEventListener('keydown',event=>{
    if(!paint)return
    if(event.code==='KeyR' && !event.repeat)restore()
    if(!drivingKeys.includes(event.code))return
    event.preventDefault()
    if(phase==='ready' && ['ArrowUp','KeyW'].includes(event.code))start()
    keys.add(event.code)
})
window.addEventListener('keyup',event=>keys.delete(event.code))
window.addEventListener('blur',()=>keys.clear())
document.addEventListener('visibilitychange',()=>keys.clear())
for(const button of main.querySelectorAll('[data-key]')){
    button.onpointerdown=event=>{
        event.preventDefault()
        button.setPointerCapture(event.pointerId)
        if(phase==='ready' && button.dataset.key==='ArrowUp' && paint)start()
        keys.add(button.dataset.key)
    }
    button.onlostpointercapture=()=>keys.delete(button.dataset.key)
}
function gamepad(){
    if(!document.hasFocus() || document.hidden)return null
    try{return Array.from(navigator.getGamepads?.()??[]).find(p=>p?.connected && p.mapping==='standard')}
    catch{return null}
}
function active(...codes){return Number(codes.some(k=>keys.has(k)))}
function input(){
    const pad=gamepad()
    if(Boolean(pad)!==padSeen){
        padSeen=Boolean(pad)
        $('#pad').textContent=(pad?'Xbox 手柄已连接':'手柄已断开，可使用方向键')+' · 左摇杆转向，RT 加速，LT 刹车或倒车，A 发车，X 回到检查点。'
    }
    const a=Boolean(pad?.buttons[0]?.pressed),x=Boolean(pad?.buttons[2]?.pressed)
    const gas=pad?.buttons[7]?.value??0,brake=pad?.buttons[6]?.value??0
    if((phase==='ready' && gas>.1) || (phase!=='running' && a && !lastA))start()
    if(x && !lastX)restore()
    lastA=a;lastX=x
    const axis=pad?.axes[0]??0
    // Rescale outside the stick dead zone to preserve fine steering near center.
    const analog=Math.abs(axis)>.13?Math.sign(axis)*(Math.abs(axis)-.13)/.87:0
    const digital=active('ArrowRight','KeyD')-active('ArrowLeft','KeyA')
    return {steer:digital||analog,gas:Math.max(active('ArrowUp','KeyW'),gas),brake:Math.max(active('ArrowDown','KeyS'),brake)}
}
function frame(now){
    const dt=Math.min(.06,Math.max(0,(now-previous)/1000));previous=now
    const controls=input()
    const elapsed=phase==='ready'?0:Math.max(0,now-started)
    if(phase==='running'){
        if(elapsed>=limit)end(false,limit)
        else {
            for(let i=0;i<3;i++)drive(car,controls,dt/3)
            if(car.progress>=3*length)end(true,elapsed)
        }
    }
    if(now>=nextHud){
        nextHud=now+80
        const seconds=Math.max(0,Math.ceil((limit-(phase==='ended'?finishTime:elapsed))/1000))
        $('#remaining').textContent=String(Math.floor(seconds/60)).padStart(2,'0')+':'+String(seconds%60).padStart(2,'0')
        $('#speed').textContent=Math.round(Math.abs(car.speed)*3.6)
        $('#lap').textContent=Math.max(1,Math.min(3,1+Math.floor(car.progress/length)))+' / 3'
    }
    paint(car,controls.steer,dt,snap);snap=false
    requestAnimationFrame(frame)
}
if(paint)requestAnimationFrame(frame)
