import './solo.css'
import { setGameAdviceSource } from './game-advice.js'
import { advanceSnake, freeSquare, shufflePairs, slide, trialPicker } from './solo-rules.js'

import { startTrial } from './solo-trials.js'

const descriptions = {
    '2048': ['2048 棋盘', '让相同数字相撞，相加成为更大的方块。试着拼出 2048！', '用方向键、WASD 或滑动棋盘移动方块。', '本局得分', '最高分'],
    snake: ['贪吃蛇棋盘', '吃掉红色果实，让小蛇变长。碰到墙壁或自己的身体，本局结束。', '用方向键、WASD 或滑动转向，空格键暂停。', '本局得分', '最高分'],
    memory: ['记忆翻牌棋盘', '每次翻开两张牌，找齐全部八对图案。试试用最少的步数完成！', '点按翻牌，也可用 Tab 键选牌、回车键翻开。', '已配对', '翻牌步数']
}
const keyDirections = { ArrowUp: 'up', ArrowLeft: 'left', ArrowDown: 'down', ArrowRight: 'right', w: 'up', a: 'left', s: 'down', d: 'right' }
const opposites = { up: 'down', left: 'right', down: 'up', right: 'left' }
const directions = [['left', '←', '向左'], ['up', '↑', '向上'], ['down', '↓', '向下'], ['right', '→', '向右']]

export function mountSolo(id, root) {
    const [label, rules, controls, scoreLabel, secondLabel] = descriptions[id]
    const panel = document.createElement('section')
    panel.className = 'solo-game'
    panel.innerHTML = `
        <div class="solo-console">
            <div class="solo-meter">
                <div><span>${scoreLabel}</span><strong data-score>0</strong></div>
                <div><span>${secondLabel}</span><strong data-second>0</strong></div>
            </div>
            <div class="solo-board solo-${id}" aria-label="${label}" role="group"></div>
        </div>
        <aside class="solo-guide">
            <h2>玩法说明</h2><p>${rules}</p>
            <p class="solo-input-hint">${controls}</p>
            <div class="solo-pad"></div>
            <div class="solo-actions"><button type="button" data-restart>重新开局</button></div>
            <p class="solo-message" role="status"></p><p data-rank-state role="status"></p>
        </aside>`
    root.replaceChildren(panel)
    const controller = new AbortController()
    const on = (element, event, handler) => element.addEventListener(event, handler, { signal: controller.signal })
    const get = selector => panel.querySelector(selector)
    const board = get('.solo-board')
    const status = get('.solo-message')
    const actions = get('.solo-actions')
    const restart = get('[data-restart]')
    const metrics = (score, second) => {
        get('[data-score]').textContent = score
        get('[data-second]').textContent = second
    }
    let best = 0
    const bestKey = 'personal-hub:games:' + id + ':best'
    if (id !== 'memory') {
        try { best = Math.max(0, Number(localStorage.getItem(bestKey)) || 0) } catch {}
    }
    const score = points => {
        if (points > best) {
            best = points
            try { localStorage.setItem(bestKey, best) } catch {}
        }
        metrics(points, best)
    }
    let generation = 0, ready = false
    const rankState = get('[data-rank-state]')
    const ui = { board, status, score, metrics, actions, on }
    async function newRound() {
        const current = ++generation
        ready = false
        game.stop?.()
        board.inert = actions.inert = true
        rankState.textContent = '正在连接计分服务…'
        const trial = await startTrial(id).catch(() => null)
        if (current !== generation) return
        rankState.textContent = trial ? '' : '本局离线游玩。'
        const run = {
            trial, pick: trialPicker(trial?.seed), moves: [],
            track(direction) {
                if (!this.trial) return
                if (this.moves.length >= 65536) { this.offline(); return }
                this.moves.push(direction[0].toUpperCase())
            },
            offline() {
                this.trial = null
                if (generation === current) rankState.textContent = '本局离线游玩。'
            },
            ranked() {
                if (generation === current) rankState.textContent = '本局成绩已计入排行榜。'
            },
            async finish() {
                if (!this.trial) return
                try {
                    await this.trial.send({ action: 'finish', moves: this.moves.join('') })
                    this.ranked()
                } catch {
                    if (generation === current) rankState.textContent = '成绩未能通过在线结算，本局成绩保留在本机。'
                }
            },
        }
        game.reset(run)
        ready = true
        board.inert = actions.inert = false
    }
    const game = id === '2048' ? tilesGame(ui) : id === 'snake' ? snakeGame(ui) : memoryGame(ui)
    setGameAdviceSource(root, () => ready ? { progress: { round: generation, ...game.progress() } } : null)
    on(restart, 'click', newRound)
    if (game.move) {
        const pad = get('.solo-pad')
        for (const [direction, arrow, name] of directions) {
            const button = document.createElement('button')
            button.type = 'button'
            button.textContent = arrow
            button.setAttribute('aria-label', name)
            on(button, 'click', () => { if (ready) game.move(direction) })
            pad.append(button)
        }
        on(window, 'keydown', event => {
            if (!ready || document.hidden || event.altKey || event.ctrlKey || event.metaKey) return
            if (event.target !== document.body && event.target !== window && !panel.contains(event.target)) return
            const direction = keyDirections[event.key] || keyDirections[event.key.toLowerCase()]
            if (direction) {
                event.preventDefault()
                game.move(direction)
            } else if (event.code === 'Space' && game.pause && !event.target.closest?.('button')) {
                event.preventDefault()
                if (!event.repeat) game.pause()
            }
        })
        let contact = null
        on(board, 'pointerdown', event => {
            if (!ready || !event.isPrimary || event.button !== 0) return
            contact = { x: event.clientX, y: event.clientY, id: event.pointerId }
            board.setPointerCapture(event.pointerId)
        })
        on(board, 'pointerup', event => {
            if (!ready || !contact || contact.id !== event.pointerId) return
            const dx = event.clientX - contact.x
            const dy = event.clientY - contact.y
            contact = null
            if (Math.max(Math.abs(dx), Math.abs(dy)) < 18) return
            game.move(Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? 'right' : 'left') : (dy > 0 ? 'down' : 'up'))
        })
        on(board, 'pointercancel', () => { contact = null })
        board.tabIndex = 0
    }
    if (game.visibility) on(document, 'visibilitychange', () => { if (ready) game.visibility() })
    newRound()
    return () => {
        generation++
        controller.abort()
        game.stop?.()
        panel.remove()
    }
}

function tilesGame({ board, status, score }) {
    let tiles, points, won, over, run
    function spawn() {
        const choices = []
        tiles.forEach((value, index) => { if (!value) choices.push(index) })
        if (!choices.length) return -1
        const index = choices[run.pick(choices.length)]
        tiles[index] = run.pick(10) < 9 ? 2 : 4
        return index
    }
    function render(fresh) {
        board.innerHTML = tiles.map((value, index) =>
            `<span class="solo-tile${index === fresh ? ' solo-new' : ''}" data-level="${Math.min(11, Math.log2(value || 1))}">${value || ''}</span>`
        ).join('')
        score(points)
    }
    function reset(round) {
        run = round
        tiles = Array(16).fill(0)
        points = 0
        won = false
        over = false
        status.textContent = ''
        spawn()
        render(spawn())
    }
    function move(direction) {
        if (over) return
        const next = slide(tiles, direction)
        if (!tiles.some((value, index) => value !== next.board[index])) return
        run.track(direction)
        tiles = next.board
        points += next.points
        const fresh = spawn()
        if (!won && tiles.includes(2048)) {
            won = true
            status.textContent = '拼出 2048！继续挑战更高分。'
        }
        if (!tiles.includes(0) && !tiles.some((v, i) => (i % 4 !== 3 && v === tiles[i + 1]) || v === tiles[i + 4])) {
            over = true
            run.finish()
            status.textContent = '棋盘已满，没有可合并的方块。本局得分 ' + points + '。'
        }
        render(fresh)
    }
    return { reset, move, progress: () => ({ board: [...tiles], score: points, status: over ? 'finished' : 'playing' }) }
}

function snakeGame({ board, status, score, actions, on }) {
    const side = 16
    const control = document.createElement('button')
    control.type = 'button'
    control.className = 'solo-primary'
    actions.prepend(control)
    let body, heading, queue, food, phase, timer, points, run
    const stop = () => clearTimeout(timer)
    function render() {
        const pieces = body.map((cell, index) => square(cell, index ? 'solo-segment' : 'solo-head solo-face-' + heading))
        if (food !== null) pieces.push(square(food, 'solo-fruit'))
        board.innerHTML = pieces.join('')
        score(points)
        control.hidden = phase === 'over'
        control.textContent = phase === 'running' ? '暂停' : phase === 'paused' ? '继续游戏' : '开始游戏'
    }
    function square(cell, className) {
        return `<span aria-hidden="true" class="${className}" style="grid-area:${Math.floor(cell / side) + 1}/${cell % side + 1}"></span>`
    }
    function reset(round) {
        stop()
        run = round
        body = [7 * side + 6, 7 * side + 5, 7 * side + 4]
        heading = 'right'
        queue = []
        food = 7 * side + 10
        points = 0
        phase = 'ready'
        status.textContent = ''
        render()
    }
    function schedule() {
        timer = setTimeout(tick, Math.max(95, 210 - Math.floor(points / 10) * 5))
    }
    function tick() {
        if (phase !== 'running') return
        if (document.hidden) { pause(); return }
        if (queue.length) heading = queue.shift()
        run.track(heading)
        const next = advanceSnake(body, heading, food, side)
        if (next) {
            body = next
            if (body[0] === food) {
                points += 10
                food = freeSquare(body, side, run.pick)
            }
        }
        if (!next || food === null) {
            phase = 'over'
            run.finish()
            status.textContent = (next ? '太棒了，小蛇占满棋盘！' : '撞到了！') + '本局得分 ' + points + '。'
        } else schedule()
        render()
    }
    function pause() {
        if (phase === 'over') return
        if (phase === 'running') {
            stop()
            phase = 'paused'
            status.textContent = '游戏已暂停。'
        } else {
            if (document.hidden) return
            phase = 'running'
            status.textContent = ''
            schedule()
        }
        render()
    }
    function move(direction) {
        if (phase === 'over' || phase === 'paused' || document.hidden) return
        const last = queue.at(-1) || heading
        if (direction === opposites[last]) return
        if (direction !== last && queue.length < 2) queue.push(direction)
        if (phase === 'ready') pause()
    }
    on(control, 'click', () => { pause(); board.focus({ preventScroll: true }) })
    return { reset, move, pause, stop, progress: () => ({
        board: { cols: side, body: [...body], heading, food }, score: points, status: phase
    }), visibility: () => { if (document.hidden && phase === 'running') pause() } }
}

const symbols = [
    ['★', '星星'], ['♥', '爱心'], ['☾', '月亮'], ['◆', '宝石'],
    ['✿', '小花'], ['♫', '音符'], ['⚡', '闪电'], ['☀', '太阳']
]
function memoryGame({ board, status, metrics, on }) {
    let deck, open, matched, turns, timer, run, seen, step, busy
    let generation = 0
    const stop = () => { clearTimeout(timer); generation++ }
    function reset(round) {
        stop()
        run = round
        seen = new Set()
        step = 0
        busy = false
        deck = shufflePairs(symbols.length)
        open = []
        matched = new Set()
        turns = 0
        status.textContent = ''
        board.innerHTML = deck.map((_, i) => `<button type="button" class="solo-card" data-card="${i}"></button>`).join('')
        render()
    }
    function render() {
        Array.from(board.children).forEach((button, index) => {
            const complete = matched.has(index)
            const visible = complete || open.includes(index)
            const [symbol, name] = symbols[deck[index]]
            button.classList.toggle('solo-flipped', visible)
            button.classList.toggle('solo-matched', complete)
            button.setAttribute('aria-label', '第 ' + (index + 1) + ' 张，' + (visible ? name + (complete ? '，已配对' : '') : '未翻开'))
            button.setAttribute('aria-disabled', String(complete || visible || open.length === 2))
            button.innerHTML = visible ? `<b aria-hidden="true">${symbol}</b>` : '<i aria-hidden="true"></i>'
        })
        metrics(matched.size / 2 + ' / ' + symbols.length, turns)
    }
    function conceal() {
        clearTimeout(timer)
        timer = setTimeout(() => { open = []; render() }, 850)
    }
    on(board, 'click', async event => {
        const button = event.target.closest('[data-card]')
        if (!button || busy || open.length === 2) return
        const index = Number(button.dataset.card)
        if (open.includes(index) || matched.has(index)) return
        if (run.trial) {
            const current = generation
            busy = true
            try {
                const reply = await run.trial.send({ action: 'flip', card: index, step: ++step })
                if (generation !== current) return
                // Preserve every already-seen face when filling the local
                // fallback deck with the server's newly revealed card.
                if (deck[index] !== reply.symbol) {
                    const other = deck.findIndex((symbol, i) => !seen.has(i) && symbol === reply.symbol)
                    if (other < 0) throw new Error('卡牌状态不同步')
                    ;[deck[index], deck[other]] = [deck[other], deck[index]]
                }
                seen.add(index)
                if (reply.ranked) run.ranked()
            } catch {
                if (generation !== current) return
                run.offline()
            } finally {
                if (generation === current) busy = false
            }
        }
        open.push(index)
        if (open.length === 2) {
            turns++
            const [a, b] = open
            if (deck[a] === deck[b]) {
                matched.add(a).add(b)
                open = []
                status.textContent = matched.size === deck.length ? '全部找齐！一共用了 ' + turns + ' 步。' : '配对成功！'
            } else {
                status.textContent = '这两张不同，再试一次。'
                conceal()
            }
        } else status.textContent = ''
        render()
    })
    return { reset, stop, progress: () => ({
        board: { faces: deck.map((value, i) => open.includes(i) || matched.has(i) ? symbols[value][1] : null), matched: [...matched] },
        steps: turns, status: matched.size === deck.length ? 'finished' : 'playing'
    }), visibility: () => { if (open.length === 2) document.hidden ? clearTimeout(timer) : conceal() } }
}
