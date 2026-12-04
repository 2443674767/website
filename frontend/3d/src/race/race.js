import {circuit,carColor} from './circuit.js'

const $=selector=>document.querySelector(selector)
const draw=circuit($('canvas'))
let room=new URLSearchParams(location.search).get('room')||''
let token='', state, received=0, busy=false, desiredLane=null
try {
    token=sessionStorage.getItem('race:'+room)||''
    $('#name').value=localStorage.getItem('personal-hub-map-nickname')||''
} catch {}
if(room) $('#enter').textContent='加入比赛'
const laneNames=['内道','中道','外道']
function render(){
    const mine=state.drivers.find(p=>p.id===state.me)
    $('form').hidden=true
    $('#board').hidden=false
    $('#lobby').hidden=Boolean(state.start)
    $('#start').hidden=state.me!==1
    $('#drive').hidden=!state.start||state.done||Boolean(mine.finish)
    $('#again').hidden=!state.done
    $('#heading').textContent=state.done?'比赛成绩':state.start?'比赛中':'候场区'
    $('#laps').textContent=Math.min(state.laps,1+Math.floor(mine.distance/state.lap))+' / '+state.laps
    const sector=Math.floor(mine.distance*state.line.length/state.lap)
    $('#guidance').textContent=laneNames[mine.lane]+' · 当前加速带在'+laneNames[state.line[sector%state.line.length]]
    const lane=desiredLane??mine.lane
    $('#left').disabled=lane===0||state.now<state.start
    $('#right').disabled=lane===2||state.now<state.start
    $('ol').replaceChildren(...state.drivers.map((p,i)=>{
        const row=document.createElement('li'),name=document.createElement('span'),score=document.createElement('b')
        row.classList.toggle('mine',p.id===state.me)
        name.textContent=(i+1)+'. '+p.name+' #'+p.id+(p.id===state.me?'（我）':'')
        name.style.borderLeft='4px solid '+carColor(p.id)
        name.style.paddingLeft='7px'
        score.textContent=p.finish?(p.finish/1000).toFixed(2)+' 秒':Math.floor(p.distance)+' m'
        row.append(name,score);return row
    }))
}
async function send(action,lane){
    if(busy)return
    busy=true
    $('#enter').disabled=true
    try{
        const res=await fetch('/api/world/race',{method:'POST',headers:{'Content-Type':'application/json','Authorization':'Bearer '+token},
            body:JSON.stringify({room,action,name:$('#name').value,lane}),signal:AbortSignal.timeout(5000)})
        if(!res.ok){
            if(res.status===404||res.status===403 && action==='state'){
                state=null;token='';$('form').hidden=false
                for(const id of ['#board','#lobby','#drive']) $(id).hidden=true
                $('#again').hidden=false
            }
            throw new Error(await res.text())
        }
        state=await res.json();received=performance.now();room=state.id;token=state.token
        if(action==='create'||action==='join'){
            const next=new URL(location.href)
            next.searchParams.set('room',room)
            history.replaceState(null,'',next)
            try{sessionStorage.setItem('race:'+room,token)}catch{}
        }
        $('#message').textContent=''
        render()
    }catch(e){$('#message').textContent=e.message}
    finally{busy=false;$('#enter').disabled=false}
}
$('form').onsubmit=e=>{e.preventDefault();send(room?'join':'create')}
let startRequested=false
$('#start').onclick=()=>{
    startRequested=true
    $('#start').disabled=true
}
$('#invite').onclick=async()=>{
    const link=$('#link');link.value=location.href
    try{await navigator.clipboard.writeText(link.value);$('#invite').textContent='邀请链接已复制'}
    catch{link.hidden=false;link.select()}
}
function shift(delta){
    if(!state||$('#drive').hidden||state.now<state.start)return
    desiredLane=Math.max(0,Math.min(2,(desiredLane??state.drivers.find(p=>p.id===state.me).lane)+delta))
    render()
}
$('#left').onclick=()=>shift(-1)
$('#right').onclick=()=>shift(1)
window.addEventListener('keydown',e=>{
    if(!$('#drive').hidden && ['ArrowLeft','ArrowRight'].includes(e.key)){
        e.preventDefault();if(!e.repeat)shift(e.key==='ArrowLeft'?-1:1)
    }
})
let nextSync=0
function frame(t){
    const now=state?state.now+t-received:0
    const active=state?.start && now>=state.start && !state.done
    draw(state,active?Math.min(.3,Math.max(0,(now-Math.max(state.now,state.start))/1000)):0)
    if(state){
        const seconds=state.start?Math.max(0,Math.ceil((state.end-Math.max(now,state.start))/1000)):170
        $('#clock').textContent=state.done?'—':String(Math.floor(seconds/60)).padStart(2,'0')+':'+String(seconds%60).padStart(2,'0')
        $('#phase').textContent=state.done?'已结算':active?'竞速中':state.start?'发车 '+Math.ceil((state.start-now)/1000):'等待发车'
        if(startRequested && !busy){
            startRequested=false
            send('start').finally(()=>{ $('#start').disabled=false })
        } else if(!state.done && !busy && (desiredLane!==null || t>=nextSync)){
            const lane=desiredLane;desiredLane=null
            nextSync=t+(state.start?240:1100)
            send(lane===null?'state':'drive',lane)
        }
    }
    requestAnimationFrame(frame)
}
if(room&&token)send('state')
requestAnimationFrame(frame)
