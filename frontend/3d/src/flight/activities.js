import {mapChatURL} from '../javascript/World/MapNickname.js'
import './activities.css'

export async function mountActivity(id, host, context) {
    const {signal, openFrame} = context
    if(signal.aborted) return
    if(id === 'arcade') return openFrame('/games/?embed=flight', '小游戏厅')
    if(id === 'chat') return openFrame(mapChatURL(context.nickname).replace('/chat/', '/chat/flight/'), '聊天室')
    if(id === 'mountain') {
        const frame = openFrame('/race/?mode=mountain&embed=flight', '云脊越野赛')
        frame.flightRace = context.room?.race
        return
    }
    const stage = document.createElement('section')
    stage.className = 'island-activity'
    host.replaceChildren(stage)
    if(id === 'playground') {
        const {mountBowling} = await import('./bowling.js')
        if(!signal.aborted) mountBowling(stage, signal)
    } else if(id === 'wigs') {
        const {mountWigs} = await import('./wigs.js')
        if(!signal.aborted) mountWigs(stage, context.aircraft, signal)
    } else if(id === 'konami') mountLemons(stage, signal)
}

const directions = {ArrowUp:'↑',ArrowDown:'↓',ArrowLeft:'←',ArrowRight:'→',b:'B',a:'A'}

function mountLemons(stage, signal) {
    const sequence = ['ArrowUp','ArrowUp','ArrowDown','ArrowDown','ArrowLeft','ArrowRight','ArrowLeft','ArrowRight']
    if(!matchMedia('(pointer:coarse)').matches) sequence.push('b','a')
    stage.innerHTML = `<h3>柠檬密令</h3><div class="lemon-screen">
        <div class="lemon-shower" aria-hidden="true"></div><div class="lemon-sequence" aria-label="按键顺序"></div>
        <p role="status">按图示顺序输入，召唤柠檬雨。</p></div><div class="lemon-pad"></div>`
    const steps = stage.querySelector('.lemon-sequence'), pad = stage.querySelector('.lemon-pad')
    const shower = stage.querySelector('.lemon-shower'), status = stage.querySelector('[role=status]')
    for(const key of sequence) {
        const step = document.createElement('span')
        step.textContent = directions[key]
        steps.append(step)
    }
    let history = [], wins = 0
    function press(key) {
        history.push(key)
        if(history.length > sequence.length) history.shift()
        let matched = Math.min(history.length,sequence.length)
        while(matched && !sequence.slice(0,matched).every((k,i)=>k===history[history.length-matched+i])) matched--
        Array.from(steps.children).forEach((node,i) => node.toggleAttribute('data-active',i<matched))
        if(matched !== sequence.length) {
            status.textContent = matched ? '已输入 '+matched+' / '+sequence.length : '从第一个 ↑ 重新输入'
            return
        }
        history = []
        wins++
        status.textContent = '柠檬雨！已成功召唤 '+wins+' 次'
        shower.replaceChildren()
        for(let i=0;i<Math.min(30,6+wins*4);i++) {
            const lemon = document.createElement('i')
            lemon.dataset.lemon = ''
            lemon.style.left = (3+Math.random()*90)+'%'
            lemon.style.animationDelay = Math.random()*.7+'s'
            shower.append(lemon)
        }
    }
    for(const key of new Set(sequence)) {
        const button = document.createElement('button')
        button.type = 'button'
        button.dataset.code = key
        button.textContent = directions[key]
        button.onclick = () => press(key)
        pad.append(button)
    }
    stage.ownerDocument.addEventListener('keydown', event => {
        const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
        if(!sequence.includes(key) || event.ctrlKey || event.metaKey || event.altKey) return
        event.preventDefault()
        if(!event.repeat) press(key)
    }, {signal,capture:true})
    const screen = stage.querySelector('.lemon-screen')
    let start
    screen.onpointerdown = event => {
        screen.setPointerCapture(event.pointerId)
        start = [event.clientX,event.clientY]
    }
    screen.onpointercancel = () => { start = null }
    screen.onpointerup = event => {
        if(!start) return
        const x = event.clientX-start[0], y = event.clientY-start[1]
        start = null
        if(Math.max(Math.abs(x),Math.abs(y))<22) return
        press(Math.abs(x)>Math.abs(y) ? (x>0?'ArrowRight':'ArrowLeft') : (y>0?'ArrowDown':'ArrowUp'))
    }
}
