import { createDestinationNavigation } from './destinations.js'

import { bindFlightMusic } from './music.js'
import { createIslandVisit } from './islandVisit.js'

const flightKeys = new Set(['KeyW', 'KeyS', 'KeyA', 'KeyD', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Space', 'ShiftLeft', 'ShiftRight', 'KeyR', 'KeyV'])
const bearings = ['北', '东北', '东', '东南', '南', '西南', '西', '西北']

export function createFlightControls({map, reset, view, destinations, motion, getNickname, getRoom, aircraft}) {
    const root = document.createElement('section')
    root.className = 'flight-hud'
    root.tabIndex = -1
    root.setAttribute('aria-label', '飞行控制台')
    root.innerHTML = `
        <div class="flight-heading"><i class="flight-compass" aria-hidden="true"></i><div><strong data-title></strong><span data-bearing></span></div></div>
        <audio loop preload="none"></audio>
        <div class="flight-actions"><button type="button" data-music aria-label="飞行配乐《流水》" aria-pressed="false">音乐</button><button type="button" data-help aria-expanded="false" aria-controls="flight-help">操控</button><button type="button" data-home>返回选图</button></div>
        <div id="flight-help" class="flight-help" hidden><b>飞行操控</b><p><kbd>W</kbd> <kbd>S</kbd> 前进 / 后退<br><kbd>A</kbd> <kbd>D</kbd> 向左 / 向右转<br><kbd>空格</kbd> / <kbd>Shift</kbd> 上升 / 下降<br><kbd>V</kbd> 切换视角<br><kbd>R</kbd> 回到起飞点</p><p class="flight-touch-help">拖动左摇杆前进、后退和转向。按住右侧箭头升降，松开后悬停。点仪表旁的视角按钮切换镜头。</p><button type="button" data-reset>回到起飞点</button>
            <p class="flight-music-credit">配乐《流水》由 Charlie Huang 于 2006 年以古琴演奏。本站节选<a href="https://commons.wikimedia.org/wiki/File:Liu_Shui.ogg" target="_blank" rel="noopener noreferrer">原录音</a>，调整音量与低频，并剪辑为循环。原录音与剪辑均依 <a href="https://creativecommons.org/licenses/by-sa/3.0/" target="_blank" rel="noopener noreferrer">CC BY-SA 3.0</a> 授权。</p>
        </div>
        <section class="flight-navigation" aria-label="飞行导航">
            <button type="button" data-choose aria-haspopup="dialog" aria-controls="flight-destinations">选择飞行目的地</button>
            <span data-route></span>
            <button type="button" data-enter hidden></button>
        </section>
        <dialog id="flight-destinations" class="flight-destinations" aria-labelledby="flight-destinations-title">
            <header><h2 id="flight-destinations-title">选择飞行目的地</h2><button type="button" data-close>关闭</button></header>
            <div class="flight-destination-list"></div>
        </dialog>
        <div class="flight-voice"></div>
        <div class="flight-instruments"><div><span>高度</span><b data-alt>0</b><small>m</small></div><div><span>航速</span><b data-speed>0</b><small>m/s</small></div><button type="button" data-view title="切换视角（V）"></button></div>
        <div class="flight-stick" aria-label="飞行摇杆"><span aria-hidden="true">↑</span><i></i></div>
        <div class="flight-lift"><button type="button" aria-label="上升" data-lift="1">↑</button><button type="button" aria-label="下降" data-lift="-1">↓</button></div>`
    const title = root.querySelector('[data-title]')
    title.textContent = map.name || '群岛飞行场'
    title.title = title.textContent
    const help = root.querySelector('.flight-help'), helpButton = root.querySelector('[data-help]')
    const compass = root.querySelector('.flight-compass'), bearing = root.querySelector('[data-bearing]')
    const altitude = root.querySelector('[data-alt]'), speed = root.querySelector('[data-speed]')
    const stick = root.querySelector('.flight-stick'), puck = stick.querySelector('i')
    const keys = new Set(), lifts = new Map()
    const signal = new AbortController()
    const options = {signal: signal.signal}
    let stickPointer = null, turn = 0, forward = 0
    const vector = {turn: 0, forward: 0, lift: 0}
    const pressed = (...codes) => Number(codes.some(code => keys.has(code)))

    function releaseStick() {
        stickPointer = null
        turn = forward = 0
        puck.style.transform = ''
    }
    function clear() {
        keys.clear()
        lifts.clear()
        releaseStick()
        root.querySelectorAll('[data-active]').forEach(button => button.removeAttribute('data-active'))
    }
    const viewButton = root.querySelector('[data-view]')
    viewButton.hidden = !view
    function showView(label) {
        viewButton.textContent = '视角 · ' + label
        viewButton.setAttribute('aria-label', '切换视角，当前' + label)
    }
    function nextView() {
        if(view) showView(view.next())
    }
    if(view) showView(view.label)
    viewButton.onclick = () => {
        nextView()
        root.focus({preventScroll:true})
    }
    window.addEventListener('blur', clear, options)
    document.addEventListener('visibilitychange', clear, options)
    window.addEventListener('keydown', event => {
        if(event.altKey || event.ctrlKey || event.metaKey || !flightKeys.has(event.code)) return
        if(event.target.closest?.('input,textarea,select,[contenteditable="true"],dialog[open]')) return
        if(event.code === 'Space' && event.target.closest?.('button,a,summary')) return
        event.preventDefault()
        if(event.code === 'KeyV') { if(!event.repeat) nextView(); return }
        if(event.code === 'KeyR' && !event.repeat) { clear(); reset(); return }
        keys.add(event.code)
    }, options)
    window.addEventListener('keyup', event => keys.delete(event.code), options)
    function moveStick(event) {
        if(stickPointer !== event.pointerId) return
        const rect = stick.getBoundingClientRect(), range = rect.width * 0.32
        const x = (event.clientX - rect.left - rect.width / 2) / range
        const y = (event.clientY - rect.top - rect.height / 2) / range
        const length = Math.max(1, Math.hypot(x, y))
        turn = x / length
        forward = -y / length
        puck.style.transform = `translate(calc(-50% + ${turn * range}px), calc(-50% - ${forward * range}px))`
    }
    stick.onpointerdown = event => {
        if(stickPointer !== null) return
        stickPointer = event.pointerId
        stick.setPointerCapture(event.pointerId)
        moveStick(event)
    }
    stick.onpointermove = moveStick
    stick.onpointercancel = stick.onpointerup = stick.onlostpointercapture = event => {
        if(event.pointerId === stickPointer) releaseStick()
    }
    for(const button of root.querySelectorAll('[data-lift]')) {
        button.onpointerdown = event => {
            button.setPointerCapture(event.pointerId)
            lifts.set(event.pointerId, Number(button.dataset.lift))
            button.dataset.active = 'true'
        }
        button.onpointercancel = button.onpointerup = button.onlostpointercapture = event => {
            lifts.delete(event.pointerId)
            button.removeAttribute('data-active')
        }
    }
    helpButton.onclick = () => {
        help.hidden = !help.hidden
        helpButton.setAttribute('aria-expanded', String(!help.hidden))
    }
    root.querySelector('[data-reset]').onclick = () => {
        clear()
        reset()
        help.hidden = true
        helpButton.setAttribute('aria-expanded', 'false')
    }
    root.querySelector('[data-home]').onclick = () => { location.href = '/' }
    const visit = createIslandVisit(root, {
        reset, destinations, motion, aircraft,
        get room() { return getRoom?.() },
        get nickname() { return getNickname?.() },
        navigate(id) { navigation.select(id) }
    })
    const navigation = createDestinationNavigation(root, destinations, motion, destination => {
        clear()
        motion.velocity.set(0,0,0)
        motion.yawSpeed = 0
        visit.open(destination)
    }, clear)
    document.body.append(root)
    bindFlightMusic(root.querySelector('audio'), root.querySelector('[data-music]'), signal.signal)
    return {
        isVisiting: () => visit.dialog.open,
        voiceHost: root.querySelector('.flight-voice'),
        read() {
            const clamp = value => Math.min(1, Math.max(-1, value))
            vector.forward = clamp(forward + pressed('KeyW','ArrowUp') - pressed('KeyS','ArrowDown'))
            vector.turn = clamp(turn + pressed('KeyD','ArrowRight') - pressed('KeyA','ArrowLeft'))
            let lift = pressed('Space') - pressed('ShiftLeft','ShiftRight')
            for(const value of lifts.values()) lift += value
            vector.lift = clamp(lift)
            return vector
        },
        display() {
            navigation.display()
            const degrees = (Math.round(-motion.heading * 180 / Math.PI) % 360 + 360) % 360
            compass.style.setProperty('--heading', `${-degrees}deg`)
            bearing.textContent = `${bearings[Math.round(degrees / 45) % 8]} · ${String(degrees).padStart(3, '0')}°`
            altitude.textContent = String(Math.round(motion.position.y))
            speed.textContent = motion.velocity.length().toFixed(1)
        },
        dispose() { visit.dispose(); signal.abort(); root.remove() }
    }
}
