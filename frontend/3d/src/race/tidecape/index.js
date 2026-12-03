import {startTrial} from '../../games/solo-trials.js'
import {openGarage} from '../../garage/ui.js'
import route from './assets/route.json'
import createModelResolver from '../../javascript/modelUrls.js'
import { tidecapeModel } from '../../javascript/resourceGroups.js'
import styles from './style.css?inline'
import { RaceSession } from './session.js'
import { CircuitScene } from './scene.js'
import { layout, updatePanels, eventText } from './ui.js'

const bindings=[
    {gas:'KeyW',brake:'KeyS',left:'KeyA',right:'KeyD',item:'KeyE',reset:'KeyR'},
    {gas:'ArrowUp',brake:'ArrowDown',left:'ArrowLeft',right:'ArrowRight',item:'Slash',reset:'KeyM'}
]
export function mountTidecape(host, options={}) {
    const element=document.createElement('div')
    element.style.cssText='width:100%;height:100%;'
    const root=element.attachShadow({mode:'open'}),stage=layout(root)
    const css=document.createElement('style');css.textContent=styles;root.prepend(css);host.append(element)
    const $=sel=>root.querySelector(sel),abort=new AbortController(),listeners={signal:abort.signal}
    let round = 0
    const held=new Set()
    let scene,session,frame=0,phase='loading',previous=0,carry=0,hudTime=0,messages=[],dirty=true
    const observer=new ResizeObserver(()=>{scene?.resize();dirty=true});observer.observe(stage)
    const bestKey=id=>'tidecape:alpine-v2:'+session.humans+':'+id
    function restoreBest(){
        for(const r of session.racers.slice(0,session.humans)){
            try{r.car.best=Number(localStorage.getItem(bestKey(r.id)))||0}catch{}
        }
    }
    let lapTrials = []
    function checkpoint(actor, step) {
        const racing = session
        if (!lapTrials[actor]) return
        lapTrials[actor] = lapTrials[actor].then(async trial => {
            if (!trial) return null
            const result = await trial.send({ action: 'gate', step })
            if (result.ranked && session === racing) {
                messages[actor] = {text: '排行榜圈时 ' + (result.value / 1000).toFixed(3) + ' 秒', until: session.items.clock + 4}
            }
            return trial
        }).catch(() => null)
    }
    function event(e){
        if(!session)return
        if(e.actor<session.humans && e.kind==='sector') {
            checkpoint(e.actor,e.gate)
            options.onRaceEvent?.(e)
            return
        }
        if(e.actor<session.humans && e.kind==='lap') {
            if(e.time>0) checkpoint(e.actor,6)
            lapTrials[e.actor] = startTrial('tidecape').catch(() => null)
        }
        if(e.kind==='lap' && e.time>0 && e.actor<session.humans){
            try{localStorage.setItem(bestKey(e.actor),String(session.racers[e.actor].car.best))}catch{}
        }
        for(let id=0;id<session.humans;id++)if(id===e.actor || id===e.target){
            messages[id]={text:eventText(e,session.racers),until:session.items.clock+2.3}
        }
        options.onRaceEvent?.(e)
    }
    function menu(){
        phase='menu';held.clear();messages=[];lapTrials=[];carry=0
        $('.pause').hidden=true;$('.cover').hidden=false;$('.dashboards').hidden=true;$('.touch').hidden=true
        session=new RaceSession(route,1,event);scene.setSession(session);stage.classList.remove('split');dirty=true
    }
    function start(humans){
        if(phase!=='menu')return
        round++
        session=new RaceSession(route,humans,event);scene.setSession(session);restoreBest();phase='race'
        $('.cover').hidden=true;$('.dashboards').hidden=false;$('[data-dash="1"]').hidden=humans===1;$('.touch').hidden=humans!==1
        stage.classList.toggle('split',humans===2);previous=performance.now();hudTime=0;stage.focus();dirty=true
    }
    function pause(){
        if(phase!=='race')return
        phase='paused';held.clear();$('.pause').hidden=false;$('.touch').hidden=true
    }
    function resume(){
        if(phase!=='paused')return
        phase='race';$('.pause').hidden=true;$('.touch').hidden=session.humans!==1;previous=performance.now();stage.focus()
    }
    function handleKey(code,down,repeat=false){
        if(phase!=='race' && phase!=='paused')return false
        if(code==='KeyP'||code==='Escape'){if(down&&!repeat){if(phase==='race')pause();else resume()}return true}
        if(phase!=='race')return false
        const single=session.humans===1
        if(single && code.startsWith('Arrow'))code=({ArrowUp:'KeyW',ArrowDown:'KeyS',ArrowLeft:'KeyA',ArrowRight:'KeyD'})[code]
        for(let i=0;i<session.humans;i++){
            const keys=bindings[i];if(!Object.values(keys).includes(code))continue
            if(down){held.add(code);if(!repeat && code===keys.item)session.use(i);if(!repeat && code===keys.reset)session.reset(i)}
            else held.delete(code)
            return true
        }
        return false
    }
    for(const type of ['keydown','keyup'])stage.addEventListener(type,e=>{
        if(handleKey(e.code,type==='keydown',e.repeat)){e.preventDefault();e.stopPropagation()}
    },listeners)
    stage.addEventListener('focusout',e=>{if(!stage.contains(e.relatedTarget))pause()},listeners)
    window.addEventListener('blur',pause,listeners)
    document.addEventListener('visibilitychange',()=>{if(document.hidden)pause()},listeners)
    $('.garage').onclick=openGarage
    window.addEventListener('garagechange',()=>{dirty=true},listeners)
    window.addEventListener('storage',()=>{dirty=true},listeners)
    $('.single').onclick=()=>start(1);$('.dual').onclick=()=>start(2)
    $('.resume').onclick=resume;$('.menu').onclick=menu
    for(const btn of root.querySelectorAll('[data-key]')){
        btn.onpointerdown=e=>{e.preventDefault();btn.setPointerCapture(e.pointerId);handleKey(btn.dataset.key,true)}
        btn.onlostpointercapture=()=>handleKey(btn.dataset.key,false)
    }
    function draw(t){
        if(abort.signal.aborted)return
        if(phase==='race'){
            carry+=Math.max(0,Math.min(.12,(t-previous)/1000))
            const inputs=bindings.slice(0,session.humans).map(k=>({gas:held.has(k.gas),brake:held.has(k.brake),turn:Number(held.has(k.left))-Number(held.has(k.right))}))
            while(carry>=1/120){session.step(1/120,inputs);carry-=1/120}
            if(t>=hudTime){updatePanels(root,session,messages);hudTime=t+70}
            dirty=true
        }
        if(dirty && session){scene.render(phase==='menu');dirty=false}
        previous=t;frame=requestAnimationFrame(draw)
    }
    async function load(){
        try{
            scene=new CircuitScene($('.world'))
            let bytes=options.modelBytes
            if(!bytes){
                const resolveModel=createModelResolver(__MODEL_RELEASE_VERSION__, fetch, import.meta.env.DEV || location.hostname==='www.zhangyuan.click')
                const url=options.modelUrl ?? (await resolveModel([tidecapeModel]))[tidecapeModel]
                if(abort.signal.aborted)return
                const res=await fetch(url,{signal:abort.signal});if(!res.ok)throw Error('模型请求失败 '+res.status)
                bytes=await res.arrayBuffer()
            }
            if(abort.signal.aborted)return
            await scene.load(bytes)
            if(abort.signal.aborted)return
            menu();$('.single').disabled=false;$('.dual').disabled=false;$('.status').textContent=''
            frame=requestAnimationFrame(draw)
        }catch(e){
            if(abort.signal.aborted)return
            $('.status').textContent='赛道载入失败，请检查 WebGL 和模型资源后重新打开。';throw e
        }
    }
    const ready=load()
    function progress() {
        if (!session || phase === 'loading') return null
        const racers = session.standings().map((r, i) => ({
            name: r.name, rank: i + 1, lap: r.car.lap, nextGate: r.car.next,
            speedKmh: Math.round(Math.abs(r.speed) * 3.6), item: r.item || '', lapSeconds: Math.floor(r.car.elapsed)
        }))
        return { progress: { round, status: phase, board: { humans: session.humans, racers } } }
    }
    return {ready,pause,progress,dispose(){
        if(abort.signal.aborted)return
        abort.abort();cancelAnimationFrame(frame);observer.disconnect();held.clear();scene?.dispose();element.remove()
    }}
}
