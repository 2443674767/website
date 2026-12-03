import { ITEMS } from './items.js'
import { LIVERIES } from './session.js'

const sectors=['海峡拱桥','灯塔海湾','高山廊道','云脊回头弯','秋林山谷','港湾回程']
export const formatTime=seconds=>{
    const ticks=Math.floor(seconds*100)
    return Math.floor(ticks/6000)+':'+String(Math.floor(ticks/100)%60).padStart(2,'0')+'.'+String(ticks%100).padStart(2,'0')
}
function drawMap(canvas,p,racers) {
    const ctx=canvas.getContext('2d'),w=canvas.width,h=canvas.height
    if(!canvas.courseMap){
        const xs=p.map(a=>a[0]),ys=p.map(a=>a[1]),xmin=Math.min(...xs),xmax=Math.max(...xs),ymin=Math.min(...ys),ymax=Math.max(...ys)
        const k=Math.min((w-20)/(xmax-xmin),(h-15)/(ymax-ymin))
        const xy=(x,y)=>[(w-k*(xmax-xmin))/2+(x-xmin)*k,(h-k*(ymax-ymin))/2+(ymax-y)*k]
        const base=document.createElement('canvas');base.width=w;base.height=h
        const b=base.getContext('2d');b.strokeStyle='#ace0cb';b.lineWidth=2.5;b.lineJoin='round';b.beginPath()
        for(let i=0;i<p.length;i+=3){const q=xy(p[i][0],p[i][1]);if(i)b.lineTo(...q);else b.moveTo(...q)}
        b.closePath();b.stroke();canvas.courseMap={xy,base}
    }
    const {xy,base}=canvas.courseMap
    ctx.clearRect(0,0,w,h);ctx.drawImage(base,0,0)
    for(const r of racers){ctx.beginPath();ctx.arc(...xy(r.car.x,r.car.y),4.7,0,2*Math.PI);ctx.fillStyle=LIVERIES[r.id];ctx.fill();ctx.strokeStyle='#fff';ctx.stroke()}
}
function dashboard(id) {
    return '<section class="dash" data-dash="'+id+'"><div class="leader"><b class="rank"></b><span class="sector"></span></div><div class="timing"></div><div class="effect" role="status"></div><canvas class="map" width="188" height="122"></canvas><div class="gear"><span class="slot"></span><strong class="speed"></strong><small>KM/H</small></div></section>'
}
export function layout(root) {
    root.innerHTML='<div class="stage" tabindex="0"><canvas class="world" aria-label="潮岬环线驾驶视图"></canvas><div class="dashboards" hidden>'+dashboard(0)+dashboard(1)+'</div><div class="cover"><article><div class="eyebrow">TIDECAPE &nbsp; / &nbsp; ALPINE GP</div><h1>潮岬环线</h1><p class="subtitle">高山道具赛</p><div class="spec"><b>10.04 <small>km</small></b><b>+437 <small>m 爬升</small></b><b>4 <small>车同场</small></b></div><div class="choices"><button class="single" disabled>单人发车 <span>↗</span></button><button class="dual" disabled>双人同屏 <span>↗</span></button></div><button class="garage">我的车库</button><p class="keys">P1　WASD 驾驶 · E 道具 · R 回正<br>P2　方向键驾驶 · / 道具 · M 回正<br>P 暂停 · 跨过发光补给线领取道具<br>排行榜取人类车手最快完整圈，按实际用时计入暂停；同屏成绩归当前访客。</p><p class="status" role="status">正在装载赛道…</p></article></div><div class="pause" hidden><article><h2>比赛暂停</h2><button class="resume">继续驾驶</button><button class="menu">返回发车区</button></article></div><div class="touch" hidden><div><button data-key="KeyA">◀</button><button data-key="KeyD">▶</button></div><div><button data-key="KeyE">道具</button><button data-key="KeyS">刹车</button><button data-key="KeyW">油门</button></div></div></div>'
    return root.querySelector('.stage')
}
export function updatePanels(root,session,messages) {
    const order=session.standings()
    session.racers.slice(0,session.humans).forEach((r,i)=>{
        const panel=root.querySelector('[data-dash="'+i+'"]'),car=r.car
        const sector=car.gates.reduce((v,g,j)=>car.i>=g?j:v,0)
        panel.querySelector('.rank').textContent=(order.indexOf(r)+1)+' / 4'
        panel.querySelector('.sector').textContent=r.name+'  ·  '+sectors[sector]+'   '+Math.round(car.height)+' m'
        panel.querySelector('.timing').textContent='L'+String(car.lap).padStart(2,'0')+'   '+formatTime(car.elapsed)+(car.best?'　最佳 '+formatTime(car.best):'')
        panel.querySelector('.speed').textContent=Math.round(Math.abs(r.speed)*3.6)
        const key=i?'/':'E',slot=panel.querySelector('.slot')
        slot.textContent=r.item?key+'　'+ITEMS[r.item].name:'等待补给'
        slot.style.color=r.item?ITEMS[r.item].color:'#c7cfc6'
        const effect=panel.querySelector('.effect')
        effect.textContent=(messages[i]?.until>session.items.clock ? messages[i].text : '') || (r.slowed>0?'减速中':r.shield>0?'护盾生效':'')
        panel.dataset.hit=String(r.slowed>0)
        drawMap(panel.querySelector('canvas'),car.p,session.racers)
    })
}
export function eventText(e, racers){
    const a=racers[e.actor].name,t=racers[e.target]?.name
    if(e.kind==='hit')return a+' 的'+ITEMS[e.item].name+'命中 '+t
    if(e.kind==='blocked')return t+' 的护盾挡住了 '+a
    if(e.kind==='pickup')return '获得'+ITEMS[e.item].name
    if(e.kind==='used')return a+' 使用了'+ITEMS[e.item].name
    if(e.kind==='no-target')return '前方 150 米内没有目标'
    if(e.kind==='lap')return e.time?'完成一圈　'+formatTime(e.time):'开始计时'
    return ''
}
