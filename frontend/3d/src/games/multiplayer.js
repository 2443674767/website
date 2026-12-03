import { mountRoomSocial, rankUpdateDue } from './room-social.js'
import { setGameAdviceSource } from './game-advice.js'
import { newRoomTicket } from './room-ticket.js'
import './multiplayer.css'
import { partyGames, makePartyStage } from './party.js'

const games = {
    ...partyGames,
    connect4: { names: ['红方', '黄方'], rule: '点击一列，让棋子落到底部。横、竖或斜向先连成四子的一方获胜。' },
    reversi: { names: ['黑方', '白方'], rule: '黑方先行。点击标有圆点的格子，翻转被夹住的对方棋子。无棋可走时自动跳过，终局时棋子多的一方获胜。' },
    dice: { rule: '轮到你时可以连续掷骰，或收分并交棒。掷出 1 点会失去本轮暂存分，先收满 30 分的人获胜。' }
}
const roomPattern = /^\d{4}$/

function readSession(key) {
    try { return JSON.parse(sessionStorage.getItem(key)) || {} } catch { return {} }
}

function playerName(game, side) {
    return games[game].names?.[side - 1] || ('玩家 ' + side)
}

function newBoard(game) {
    const board = Array(game === 'connect4' ? 42 : 64).fill(0)
    if (game === 'reversi') {
        board[27] = board[36] = 2
        board[28] = board[35] = 1
    }
    return board
}

function makeBoard(game, stage, move) {
    const drops = game === 'connect4'
    const width = drops ? 7 : 8
    const board = document.createElement('div')
    board.className = 'mp-board mp-' + game
    board.setAttribute('role', 'group')
    board.setAttribute('aria-label', drops ? '四子连珠棋盘，选择一列投子' : '黑白棋盘，使用方向键选格')
    stage.append(board)
    const starter = newBoard(game)
    const buttons = [], stones = []
    let focusIndex = drops ? 3 : 19
    for (let i = 0; i < (drops ? 7 : 64); i++) {
        const button = document.createElement('button')
        button.type = 'button'
        button.tabIndex = i === focusIndex ? 0 : -1
        button.dataset.index = i
        board.append(button)
        buttons.push(button)
        for (let y = 0; y < (drops ? 6 : 1); y++) {
            const stone = document.createElement('span')
            stone.setAttribute('aria-hidden', 'true')
            button.append(stone)
            stones[y * width + i] = stone
        }
    }
    function focus(i) {
        buttons[focusIndex].tabIndex = -1
        focusIndex = i
        buttons[i].tabIndex = 0
        buttons[i].focus({ preventScroll: true })
    }
    board.onclick = event => {
        const button = event.target.closest('button')
        if (!button) return
        const i = Number(button.dataset.index)
        focus(i)
        if (button.getAttribute('aria-disabled') === 'true') return
        move(drops ? { x: i } : { x: i % width, y: Math.floor(i / width) })
    }
    board.onkeydown = event => {
        let x = focusIndex % width
        let y = Math.floor(focusIndex / width)
        switch (event.key) {
            case 'ArrowRight': x = Math.min(width - 1, x + 1); break
            case 'ArrowLeft': x = Math.max(0, x - 1); break
            case 'ArrowDown': if (drops) return; y = Math.min(7, y + 1); break
            case 'ArrowUp': if (drops) return; y = Math.max(0, y - 1); break
            case 'Home': x = 0; break
            case 'End': x = width - 1; break
            default: return
        }
        event.preventDefault()
        focus(y * width + x)
    }
    const totals = document.createElement('p')
    if (!drops) {
        totals.className = 'mp-totals'
        stage.append(totals)
    }
    return (state, canMove) => {
        const values = state?.board?.length === starter.length ? state.board : starter
        const legal = new Set(state?.legal)
        stones.forEach((stone, i) => { stone.dataset.side = values[i] })
        buttons.forEach((button, i) => {
            const playable = canMove && (drops ? !values[i] : legal.has(i))
            button.setAttribute('aria-disabled', String(!playable))
            if (drops) {
                const stack = Array.from({ length: 6 }, (_, y) => values[(5 - y) * width + i])
                    .filter(Boolean).map(value => playerName(game, value))
                button.setAttribute('aria-label', '第 ' + (i + 1) + ' 列，' + (stack.length ? '从下往上为' + stack.join('、') : '空列'))
            } else {
                const square = String.fromCharCode(65 + i % width) + (1 + Math.floor(i / width))
                const name = values[i] ? playerName(game, values[i]) + '棋子' : '空格'
                button.setAttribute('aria-label', square + '，' + name + (playable ? '，可落子' : ''))
            }
        })
        if (!drops) totals.textContent = '黑棋 ' + values.filter(v => v === 1).length + '　/　白棋 ' + values.filter(v => v === 2).length
    }
}

function makeDice(stage, move) {
    stage.innerHTML = `<div class="mp-dice">
        <div class="mp-tray"><span class="mp-die" role="img"></span><div><small>本轮暂存</small><strong class="mp-pot">0</strong></div></div>
        <div class="mp-dice-actions"><button type="button" class="mp-roll mp-primary">掷骰子</button><button type="button" class="mp-bank">收分交棒</button></div>
        <ol class="mp-scores" aria-label="玩家得分"></ol>
    </div>`
    const die = stage.querySelector('.mp-die'), pot = stage.querySelector('.mp-pot')
    const roll = stage.querySelector('.mp-roll'), bank = stage.querySelector('.mp-bank')
    const list = stage.querySelector('.mp-scores')
    roll.onclick = () => move({ choice: 'roll' })
    bank.onclick = () => move({ choice: 'bank' })
    return (state, canMove) => {
        const face = state?.die || 0
        die.textContent = face ? ['⚀', '⚁', '⚂', '⚃', '⚄', '⚅'][face - 1] : '·'
        die.setAttribute('aria-label', face ? '最近掷出 ' + face + ' 点' : '等待掷骰')
        pot.textContent = state?.pot || 0
        roll.disabled = !canMove
        bank.disabled = !canMove || !state.pot
        const players = state?.players || 0
        if (list.children.length !== players) {
            list.replaceChildren()
            for (let i = 0; i < players; i++) {
                const item = document.createElement('li')
                item.append(document.createElement('span'), document.createElement('strong'))
                list.append(item)
            }
        }
        Array.from(list.children).forEach((item, i) => {
            item.classList.toggle('current', state.status === 'playing' && state.turn === i + 1)
            item.firstChild.textContent = playerName('dice', i + 1) + (state.side === i + 1 ? '（你）' : '')
            item.lastChild.textContent = (state.scores?.[i] || 0) + ' 分'
        })
    }
}

export function mountMultiplayer(game, root, joinRoom = '') {
    const dice = game === 'dice'
    const party = partyGames[game]
    const group = dice || !!party
    const key = 'hub.arcade.' + game + '.v1'
    const session = readSession(key)
    session.seats ||= {}
    session.tickets ||= {}
    function save() {
        try { sessionStorage.setItem(key, JSON.stringify(session)) } catch { /* Play in memory when storage is unavailable. */ }
    }
    const invited = joinRoom || new URL(location.href).searchParams.get('room') || ''
    let room = invited || session.current
    let token = session.seats[room]
    if (!token) room = ''
    let state = null, pending = null, timer, disposed = false, syncing = false
    let error = '', copyMessage = ''
    root.innerHTML = `<div class="mp-layout">
        <section class="mp-panel" aria-label="游戏房间">
            <div class="mp-entry"><button class="mp-create mp-primary" type="button">创建房间</button>
                <form class="mp-join-form"><label>房间码<input class="mp-code" inputmode="numeric" pattern="[0-9]{4}" minlength="4" maxlength="4" autocomplete="off" placeholder="4 位数字" required></label><button class="mp-join" type="submit">加入房间</button></form>
            </div>
            <div class="mp-room" hidden><small>房间码</small><strong class="mp-room-code"></strong>
                <div class="mp-room-actions"><button type="button" class="mp-copy">复制邀请链接</button><button type="button" class="mp-switch">换房间</button></div>
                <button type="button" class="mp-start mp-primary" hidden>开始游戏</button>
            </div>
            <p class="mp-status" role="status"></p><p class="mp-copy-message" role="status"></p><p class="mp-error" role="alert"></p>
            <p class="mp-rule"></p>
        </section>
        <section class="mp-stage" aria-label="游戏区"></section></div>`
    const get = selector => root.querySelector(selector)
    const input = get('.mp-code'), start = get('.mp-start')
    input.value = invited
    get('.mp-rule').textContent = games[game].rule
    const stage = get('.mp-stage')
    const paintGame = party ? makePartyStage(party, stage, move) : dice ? makeDice(stage, move) : makeBoard(game, stage, move)

    const paintSocial = mountRoomSocial(root, remote)
    setGameAdviceSource(root, () => !disposed && state?.room === room && token && state.side ?
        { room, token, progress: { round: state.round, revision: state.revision } } : null)

    function statusText() {
        if (!room) return group ? '房间可坐 2 至 6 人。人齐后由房主开局。' : '创建房间邀请朋友，或输入房间码加入。'
        if (!state) return '正在恢复房间…'
        const you = group ? '你是玩家 ' + state.side : '你执' + playerName(game, state.side).slice(0, 1) + '棋'
        if (state.status === 'waiting') {
            if (!group) return you + '，等待朋友加入。'
            return you + ' · 已到 ' + state.players + '/6 人。' + (state.side !== 1 ? '等待房主开局。' : state.players < 2 ? '至少 2 人即可开局。' : '可以开局，也可继续邀请朋友。')
        }
        if (state.status === 'draw' && party) {
            const high = Math.max(...state.scores)
            const tied = state.scores.flatMap((score, i) => score === high ? [i + 1] : [])
            return '并列获胜：玩家 ' + tied.join('、')
        }
        if (state.status === 'draw') return '本局平分，和棋。'
        if (state.status === 'won') return (state.side === state.winner ? '你赢了！' : playerName(game, state.winner) + '获胜。')
        if (state.side === state.turn) return you + ' · ' + (party ? '轮到你行动。' : dice ? '轮到你掷骰或收分。' : '轮到你落子。')
        return you + ' · 等待' + playerName(game, state.turn) + (group ? '行动。' : '落子。')
    }
    function paint() {
        const busy = !!pending && pending.action !== 'state'
        get('.mp-entry').hidden = !!room
        get('.mp-room').hidden = !room
        get('.mp-create').disabled = get('.mp-join').disabled = input.disabled = busy
        get('.mp-room-code').textContent = room || ''
        start.hidden = !group || state?.side !== 1 || state?.status !== 'waiting'
        start.disabled = busy || syncing || !(state?.players >= 2)
        get('.mp-status').textContent = statusText() + (state?.rankPractice ? ' 同一访客使用了多个座位，本局仅作练习。' : '')
        get('.mp-error').textContent = error
        get('.mp-copy-message').textContent = copyMessage
        paintSocial(state, busy || syncing)
        paintGame(state, !busy && !syncing && state?.status === 'playing' && state.turn === state.side)
    }
    function changeURL(value) {
        const url = new URL(location.href)
        if (value) url.searchParams.set('room', value)
        else url.searchParams.delete('room')
        history.replaceState(history.state, '', url)
    }
    function interrupt() {
        clearTimeout(timer)
        pending?.controller.abort()
        pending = null
    }
    function schedule(delay) {
        if (!disposed && room)
            timer = setTimeout(() => remote('state'), delay)
    }
    async function remote(action, fields = {}) {
        if (disposed || (pending && (pending.action !== 'state' || action === 'state'))) return
        interrupt()
        const controller = new AbortController()
        const task = { action, controller }
        pending = task
        const timeout = setTimeout(() => controller.abort(), 7500)
        const entering = action === 'create' || action === 'join'
        const ticket = action === 'join' ? fields.room : 'create'
        let delay = 1100
        try {
            const payload = entering ? { action, game, ...fields } : { action, room, ...fields }
            if (entering) {
                session.tickets[ticket] ||= newRoomTicket()
                save()
            }
            payload.token = entering ? session.tickets[ticket] : token
            if (action !== 'state') { error = ''; paint() }
            const response = await fetch('/api/world/arcade', { method: 'POST', cache: 'no-store',
                headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload), signal: controller.signal })
            if (pending !== task) return
            const data = await response.json()
            if (pending !== task) return
            if (!response.ok) {
                if (action === 'state' && [403, 404, 410].includes(response.status)) {
                    delete session.seats[room]
                    if (session.current === room) delete session.current
                    save()
                    input.value = room
                    room = ''; token = ''; state = null
                }
                throw new Error(data.error || '房间请求失败，请重试。')
            }
            if (entering) {
                room = data.room
                token = data.token || payload.token
                delete session.tickets[ticket]
                session.seats[room] = token
                changeURL(room)
            }
            session.current = room
            if (entering || !state) save()
            if (rankUpdateDue(state, data)) {
                window.dispatchEvent(new CustomEvent('arcade-ranking-updated', { detail: game }))
            }
            state = data
            syncing = false
            error = ''
            return true
        } catch (cause) {
            if (pending !== task) return
            syncing = !!room
            error = cause.name === 'TypeError' || cause.name === 'AbortError' || cause.name === 'SyntaxError'
                ? (room ? '连接中断，正在重新连接…' : '暂时无法连接，请重试。') : cause.message
            delay = action === 'state' ? 2400 : 100
        } finally {
            clearTimeout(timeout)
            if (pending === task) {
                pending = null
                paint()
                schedule(delay)
            }
        }
    }
    function move(fields) {
        if (!syncing && state?.status === 'playing' && state.turn === state.side) remote('move', { ...fields, round: state.round, revision: state.revision })
    }
    function join(code) {
        if (!roomPattern.test(code)) { error = '请输入 4 位数字房间码。'; paint(); return }
        if (session.seats[code]) {
            room = code
            token = session.seats[code]
            changeURL(room)
            paint()
            remote('state')
        } else remote('join', { room: code })
    }
    get('.mp-create').onclick = () => remote('create')
    get('.mp-join-form').onsubmit = event => { event.preventDefault(); join(input.value.trim()) }
    start.onclick = () => remote('start')
    get('.mp-switch').onclick = () => {
        interrupt()
        delete session.current
        save()
        room = ''; token = ''; state = null; error = ''; copyMessage = ''; syncing = false
        input.value = ''
        changeURL('')
        paint()
        input.focus()
    }
    get('.mp-copy').onclick = async () => {
        const code = room
        const url = new URL('/games/', location.origin)
        url.searchParams.set('room', code)
        url.hash = game
        let message
        try { await navigator.clipboard.writeText(url.href); message = '邀请链接已复制。' }
        catch { message = '把房间码 ' + code + ' 发给朋友即可加入。' }
        if (!disposed && room === code) { copyMessage = message; paint() }
    }
    paint()
    if (room) remote('state')
    else if (joinRoom) join(joinRoom)
    return () => { disposed = true; interrupt() }
}
