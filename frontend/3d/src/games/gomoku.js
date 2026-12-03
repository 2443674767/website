import { mountRoomSocial, rankUpdateDue } from './room-social.js'
import { setGameAdviceSource } from './game-advice.js'
import { newRoomTicket } from './room-ticket.js'
import './gomoku.css'

const size = 15
const colors = ['', '黑', '白']
const directions = [[1,0],[0,1],[1,1],[1,-1]]
const sessionKey = 'hub.gomoku.room.v1'
const nameOf = index => String.fromCharCode(65 + index % size) + (1 + Math.floor(index / size))
const fresh = () => ({ board: Array(size*size).fill(0), turn: 1, winner: 0, status: 'playing' })

function line(board, index, side, dx, dy) {
    let count = 1
    let open = 0
    for (const sign of [-1, 1]) {
        let x = index % size + dx * sign
        let y = Math.floor(index / size) + dy * sign
        while (x >= 0 && x < size && y >= 0 && y < size) {
            const stone = board[y*size+x]
            if (stone !== side) {
                if (!stone) open++
                break
            }
            count++
            x += dx * sign
            y += dy * sign
        }
    }
    return { count, open }
}

function strength(board, index, side) {
    return directions.reduce((score, [x,y]) => {
        const { count, open } = line(board, index, side, x, y)
        if (count >= 5) return score + 1000000
        return score + (open ? Math.pow(8, count) * open * open : 0)
    }, 0)
}

function reply(board) {
    let best = -1
    let high = -Infinity
    board.forEach((stone, index) => {
        if (stone) return
        const score = Math.max(strength(board, index, 2) * 1.1, strength(board, index, 1))
            - Math.hypot(index % size - 7, Math.floor(index / size) - 7)
        if (score > high) { high = score; best = index }
    })
    return best
}

function put(state, index) {
    const side = state.turn
    state.board[index] = side
    if (directions.some(([dx,dy]) => line(state.board, index, side, dx, dy).count >= 5)) {
        state.status = 'won'
        state.winner = side
    } else if (state.board.every(Boolean)) state.status = 'draw'
    else state.turn = 3-side
}

function remembered() {
    try { return JSON.parse(sessionStorage.getItem(sessionKey)) } catch { return null }
}
function remember(value) {
    try {
        if (value) sessionStorage.setItem(sessionKey, JSON.stringify(value))
        else sessionStorage.removeItem(sessionKey)
    } catch { /* The current tab can still play without storage. */ }
}

export function mountGomoku(root, joinRoom = '') {
    const requestedRoom = joinRoom || new URL(location.href).searchParams.get('room')?.trim() || ''
    const validRoom = code => typeof code === 'string' && /^[0-9]{4}$/.test(code)
    const invited = validRoom(requestedRoom) ? requestedRoom : ''
    let tickets, savedSeats
    try { tickets = JSON.parse(sessionStorage.getItem(sessionKey + '.tickets')) || {} } catch { tickets = {} }
    try { savedSeats = JSON.parse(sessionStorage.getItem(sessionKey + '.seats')) || {} } catch { savedSeats = {} }
    function saveAccess() {
        try {
            sessionStorage.setItem(sessionKey + '.tickets', JSON.stringify(tickets))
            sessionStorage.setItem(sessionKey + '.seats', JSON.stringify(savedSeats))
        } catch { /* Keep credentials in memory if this browser disables storage. */ }
    }
    let seat = remembered()
    if (seat?.token && validRoom(seat.room)) { savedSeats[seat.room] = seat; saveAccess() }
    const obsolete = seat && !validRoom(seat.room)
    if (obsolete) {
        seat = null
        remember(null)
    }
    if (invited && seat?.room !== invited) seat = savedSeats[invited] || null
    let mode = (requestedRoom || seat || obsolete) ? 'online' : 'ai'
    let state = fresh()
    let timer, aiTimer, request, disposed = false
    let epoch = 0
    let activeAction = ''
    let focusCell = 112
    let last = -1
    let error = ''
    root.innerHTML = `
        <div class="g-controls">
            <label>对弈方式 <select><option value="ai">人机练习</option><option value="local">同屏双人</option><option value="online">联网对战</option></select></label>
            <button class="g-reset">重新开局</button>
        </div>
        <form class="g-room" hidden>
            <button class="g-create" type="button">创建房间</button><label>房间码 <input type="text" inputmode="numeric" maxlength="4" minlength="4" required pattern="[0-9]{4}" autocomplete="off" placeholder="4 位数字"></label><button>加入房间</button>
        </form>
        <div class="g-invite" hidden><strong></strong><button type="button">复制邀请链接</button></div>
        <p class="g-status" role="status"></p><p class="g-error" role="alert"></p>
        <div class="g-board" role="group" aria-label="十五路五子棋盘"></div>
        <p class="g-rule">黑棋先行，横、竖或斜线率先连成五子即胜。历史榜记录联网对战成绩。</p>`
    const get = selector => root.querySelector(selector)
    const board = get('.g-board'), form = get('.g-room'), invite = get('.g-invite')
    const select = get('select'), reset = get('.g-reset'), input = get('input')
    const cells = Array.from({ length: size*size }, (_, i) => {
        const cell = document.createElement('button')
        cell.type = 'button'
        cell.tabIndex = i === focusCell ? 0 : -1
        cell.dataset.i = i
        board.append(cell)
        return cell
    })
    const paintSocial = mountRoomSocial(root, remote)
    setGameAdviceSource(root, () => {
        if (disposed) return null
        if (mode !== 'online') return { progress: { mode, round: epoch, board: [...state.board], turn: state.turn, status: state.status } }
        if (!seat || !state.side || state.room !== seat.room) return null
        return { room: seat.room, token: seat.token, progress: { round: state.round, revision: state.revision } }
    })
    select.value = mode
    input.value = invited
    function paint() {
        const online = mode === 'online'
        paintSocial(online && seat && state.room === seat.room ? state : null, Boolean(activeAction && activeAction !== 'state'))
        form.hidden = !online || !!seat
        for (const button of form.querySelectorAll('button')) button.disabled = Boolean(activeAction)
        invite.hidden = !online || !seat
        invite.querySelector('strong').textContent = seat ? '房间码 ' + seat.room : ''
        reset.hidden = online && !seat
        reset.textContent = online ? '换房间' : '重新开局'
        const message = online && !seat ? '创建房间邀请朋友，或输入朋友的房间码。' :
            state.status === 'loading' ? '正在恢复棋局…' :
            state.status === 'waiting' ? '你执黑棋，等待朋友加入。' :
            state.status === 'won' ? colors[state.winner] + '棋获胜' :
            state.status === 'draw' ? '棋盘已满，本局和棋。' :
            online ? '你执' + colors[seat.side] + '棋 · ' + (seat.side === state.turn ? '轮到你落子' : '等待对手落子') :
            mode === 'ai' ? (state.turn === 1 ? '你执黑棋 · 轮到你落子' : '白棋正在思考…') : '轮到' + colors[state.turn] + '棋落子'
        get('.g-status').textContent = message + (state.rankPractice ? ' · 同一访客多席练习' : '')
        get('.g-error').textContent = error
        cells.forEach((cell, i) => {
            const side = state.board[i]
            cell.dataset.side = side
            cell.classList.toggle('latest', last === i)
            cell.setAttribute('aria-label', nameOf(i) + ' ' + (side ? colors[side]+'棋' : '空位'))
        })
    }
    function stop() {
        epoch++
        clearTimeout(timer)
        clearTimeout(aiTimer)
        request?.abort()
        activeAction = ''
    }
    function schedule(delay = 1100) {
        clearTimeout(timer)
        if (!disposed && mode === 'online' && seat)
            timer = setTimeout(() => remote('state'), delay)
    }
    async function remote(action, fields = {}) {
        if (activeAction === 'state' && action !== 'state') stop()
        if (disposed || activeAction) return
        clearTimeout(timer)
        const generation = epoch
        activeAction = action
        const controller = new AbortController()
        request = controller
        const timeout = setTimeout(() => controller.abort(), 7500)
        let retry = false
        try {
            if (action !== 'state') { error = ''; paint() }
            const entering = action === 'join' || action === 'create'
            const key = action + (fields.room || '')
            if (entering) {
                tickets[key] ||= (action === 'join' && savedSeats[fields.room]?.token) || newRoomTicket()
                saveAccess()
            }
            const identity = entering ? { token: tickets[key] } : seat
            const response = await fetch('/api/world/gomoku', {
                method:'POST', headers:{'Content-Type':'application/json'}, cache:'no-store',
                body:JSON.stringify({action, room:identity?.room, token:identity?.token, ...fields}), signal:controller.signal
            })
            const data = await response.json()
            if (generation !== epoch) return
            if (!response.ok) {
                if (seat && (response.status === 404 || response.status === 403 || response.status === 410)) {
                    delete savedSeats[seat.room]; saveAccess()
                    remember(null); seat = null; state = fresh()
                }
                throw new Error(data.error || '棋局请求失败')
            }
            if (entering) {
                seat = {room:data.room, token:data.token, side:data.side}
                remember(seat)
                savedSeats[seat.room] = seat
                delete tickets[key]
                saveAccess()
            }
            if (state.round !== data.round) last = -1
            const changes = data.board.flatMap((v,i) => v && !state.board[i] ? [i] : [])
            if (changes.length === 1) last = changes[0]
            if (rankUpdateDue(state, data)) {
                window.dispatchEvent(new CustomEvent('arcade-ranking-updated', { detail: 'gomoku' }))
            }
            state = data
            error = ''
            return true
        } catch (ex) {
            if (generation !== epoch) return
            retry = true
            error = ex.name === 'TypeError' || ex.name === 'AbortError' ? '连接中断，请检查网络。' : ex.message
        } finally {
            clearTimeout(timeout)
            if (generation === epoch) {
                activeAction = ''
                paint()
                schedule(retry ? 2600 : 1100)
            }
        }
    }
    function start() {
        stop()
        state = fresh(); last = -1; error = ''
        if (mode === 'online' && seat) {
            state.status = 'loading'
            remote('state')
        }
        paint()
    }
    function move(index) {
        if (state.board[index] || state.status !== 'playing') return
        if (mode === 'online') {
            if (seat && state.turn === seat.side) {
                // Let an intentional move supersede an in-flight status poll.
                if (activeAction === 'state') stop()
                if (!activeAction) remote('move', {x:index%size,y:Math.floor(index/size),round:state.round,revision:state.revision})
            }
            return
        }
        if (mode === 'ai' && state.turn === 2) return
        put(state, index); last = index; paint()
        if (mode === 'ai' && state.status === 'playing') {
            aiTimer = setTimeout(() => { last = reply(state.board); put(state, last); paint() }, 280)
        }
    }
    function focus(index) {
        cells[focusCell].tabIndex = -1
        focusCell = index
        cells[index].tabIndex = 0
        cells[index].focus({preventScroll:true})
    }
    board.addEventListener('click', e => {
        if (e.target.dataset.i === undefined) return
        const i = Number(e.target.dataset.i)
        focus(i); move(i)
    })
    board.addEventListener('keydown', e => {
        const step = { ArrowUp:-size, ArrowDown:size, ArrowLeft:-1, ArrowRight:1 }[e.key]
        if (!step) return
        e.preventDefault()
        focus(Math.max(0, Math.min(cells.length-1, focusCell+step)))
    })
    select.onchange = () => { mode = select.value; start() }
    reset.onclick = () => {
        if (mode === 'online') {
            seat = null; remember(null)
            const url = new URL(location.href)
            url.searchParams.delete('room')
            history.replaceState(null, '', url)
        }
        start()
    }
    get('.g-create').onclick = () => remote('create')
    form.onsubmit = e => { e.preventDefault(); remote('join',{ room:input.value.trim() }) }
    invite.querySelector('button').onclick = async () => {
        const url = new URL('/games/', location.origin)
        url.searchParams.set('room', seat.room)
        url.hash = 'gomoku'
        try { await navigator.clipboard.writeText(url.href); error = ''; get('.g-status').textContent = '邀请链接已复制' }
        catch { error = '请发送房间码 ' + seat.room + ' 给朋友。'; paint() }
    }
    start()
    if ((requestedRoom && !invited) || (obsolete && !invited)) {
        error = '房间码已升级为四位数字，请创建新房间或输入朋友的新房间码。'
        paint()
    }
    if (joinRoom && invited && !seat) remote('join', { room: invited })
    return () => { disposed = true; stop() }
}
