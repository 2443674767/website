import { startTrial } from './solo-trials.js'
import { setGameAdviceSource } from './game-advice.js'
import { puzzleProgress } from './puzzle-progress.js'
import './puzzle-page.css'

const manifests = import.meta.glob('./solo-catalog/*.json', { eager: true, import: 'default' })
export const soloPuzzles = Object.fromEntries(Object.entries(manifests).map(([path, spec]) =>
    [path.split('/').pop().slice(0, -5), spec]))

export function mountPuzzle(id, root) {
    const spec = soloPuzzles[id]
    root.innerHTML = `<section class="puzzle-panel"><div class="puzzle-surface">
        <div class="puzzle-settings" hidden><label>挑战难度 <select aria-label="挑战难度"></select></label><small>切换后重新开局</small></div>
        <p class="puzzle-message" role="status"></p><div class="puzzle-grid" role="group"></div>
        <div class="puzzle-actions"></div></div><aside class="puzzle-help"><h2>玩法说明</h2>
        <p class="puzzle-rules"></p><p class="puzzle-metric"></p><button type="button" class="puzzle-reset">重新开局</button>
        <p class="puzzle-result" role="status"></p></aside></section>`
    const get = css => root.querySelector(css)
    const grid = get('.puzzle-grid'), actions = get('.puzzle-actions'), message = get('.puzzle-message')
    const reset = get('.puzzle-reset'), result = get('.puzzle-result')
    grid.dataset.game = id
    grid.setAttribute('aria-label', spec.name + '棋盘')
    get('.puzzle-rules').textContent = spec.rules
    get('.puzzle-metric').textContent = spec.metric
    let generation = 0, closed = false, board, trial, log
    const selector = get('.puzzle-settings select')
    let difficulty = ''
    if (spec.difficulties) {
        get('.puzzle-settings').hidden = false
        for (const [value, label] of Object.entries(spec.difficulties)) selector.add(new Option(label, value))
        difficulty = selector.value = 'normal'
        selector.onchange = () => {
            difficulty = selector.value
            start()
        }
    }
    setGameAdviceSource(root, () => board ? {
        progress: puzzleProgress(board, generation, difficulty, board.steps)
    } : null)
    function control(text, action, label) {
        const btn = document.createElement('button')
        btn.type = 'button'
        btn.textContent = text
        btn.dataset.action = action
        if (label) btn.setAttribute('aria-label', label)
        return btn
    }
    function draw(view) {
        board = view
        const focused = root.contains(document.activeElement) ? document.activeElement.dataset.action : undefined
        message.textContent = view.message
        grid.style.setProperty('--columns', view.cols || 1)
        grid.replaceChildren(...(view.cells || []).map(cell => {
            const node = cell.active && !view.done ? control(cell.text, cell.action, cell.label) : document.createElement('span')
            node.textContent = cell.text
            node.dataset.kind = cell.kind || ''
            if (cell.label) { node.title = cell.label; node.setAttribute('aria-label', cell.label) }
            return node
        }))
        actions.replaceChildren(...(view.actions || []).map(action => control(action.text, action.id)))
        if (view.done) actions.replaceChildren()
        if (focused !== undefined) root.querySelector('[data-action="' + focused + '"]')?.focus({ preventScroll: true })
    }
    async function move(action) {
        if (!board || board.done) return
        const data = globalThis.hubPuzzleMove(action)
        if (!data) return
        log.push(action)
        draw(JSON.parse(data))
        if (!board.done) return
        if (!board.won) { result.textContent = '本局结束，可以重新挑战。'; return }
        const score = board.score, round = generation
        result.textContent = '通关 · ' + score + ' 分'
        if (!trial || log.length > 4096) { result.textContent += '（本地成绩）'; return }
        try {
            await trial.send({ action: 'finish', moves: log.join(',') })
            if (!closed && round === generation) result.textContent += ' · 已计入排行榜'
        } catch {
            if (!closed && round === generation) result.textContent += ' · 成绩未同步'
        }
    }
    async function start() {
        const round = ++generation
        board = null
        reset.disabled = true
        grid.replaceChildren()
        actions.replaceChildren()
        result.textContent = ''
        message.textContent = '正在准备棋盘…'
        try {
            const [, session] = await Promise.all([
                import('./puzzle-runtime.js').then(runtime => runtime.loadPuzzleRuntime()),
                startTrial(id, difficulty || undefined).catch(() => null)
            ])
            if (closed || round !== generation) return
            trial = session
            log = []
            const seed = trial?.seed ?? crypto.getRandomValues(new Uint32Array(1))[0]
            draw(JSON.parse(globalThis.hubPuzzleStart(id, seed, difficulty)))
            if (!trial) result.textContent = '本局为离线练习。'
        } catch { if (!closed && round === generation) message.textContent = '游戏资源载入失败，点击重新开局再试。' }
        finally { if (!closed && round === generation) reset.disabled = false }
    }
    const click = e => {
        const button = e.target.closest('button[data-action]')
        if (button) move(Number(button.dataset.action))
    }
    const keydown = e => {
        if (!board || e.ctrlKey || e.metaKey || e.altKey || (e.target !== document.body && !root.contains(e.target))) return
        const action = board.actions?.find(a => a.key === e.key)
        if (action) { e.preventDefault(); move(action.id) }
    }
    reset.onclick = start
    root.addEventListener('click', click)
    window.addEventListener('keydown', keydown)
    start()
    return () => { closed = true; generation++; root.removeEventListener('click', click); window.removeEventListener('keydown', keydown) }
}
