import './party-numbers.css'

// The room polls while people type or choose tiles. Keep its controls mounted
// so unchanged snapshots preserve keyboard focus and unfinished selections.
function surface(stage, type, markup) {
    let view = stage.querySelector('.pn-' + type)
    if (!view) {
        stage.innerHTML = '<div class="pn-game pn-' + type + '">' + markup + '</div>'
        view = stage.firstElementChild
    }
    return view
}

function paintBomb(stage, state, canMove, move) {
    const v = state?.detail || {}
    const panel = surface(stage, 'bomb', `
        <div class="pn-range"><span class="pn-round"></span><strong></strong><small>可猜范围 · 包含两端</small></div>
        <p class="pn-note"></p><p class="pn-previous"></p>
        <form class="pn-actions"><label>你猜的数字<input type="number" inputmode="numeric" step="1" required autocomplete="off"></label>
        <button class="pn-primary">猜这个数</button></form>`)
    const $ = s => panel.querySelector(s)
    const low = v.low ?? 1, high = v.high ?? 100
    const ended = state?.status === 'won' || state?.status === 'draw'
    $('.pn-round').textContent = v.round ? '第 ' + v.round + ' / ' + v.rounds + ' 轮' : '数字炸弹'
    $('strong').textContent = ended ? v.revealed : low + ' – ' + high
    $('small').textContent = ended ? '最后一轮的炸弹数字' : '可猜范围 · 包含两端'
    $('.pn-note').textContent = v.last || ''
    $('.pn-previous').textContent = v.hitSide ? (ended ? '最后一轮' : '上一轮') + '玩家 ' + v.hitSide + ' 猜中炸弹 ' + v.revealed + '。' : ''
    const form = $('form'), input = $('input')
    const key = [state?.room, v.round, low, high].join('/')
    if (input.dataset.range !== key) {
        input.value = ''
        input.dataset.range = key
    }
    input.min = low
    input.max = high
    input.placeholder = low + '–' + high
    input.disabled = $('button').disabled = !canMove
    form.onsubmit = event => {
        event.preventDefault()
        if (canMove && form.reportValidity()) move({ choice: 'guess', x: input.valueAsNumber })
    }
}

export const numberPartyGames = {
    numberbomb: {
        name: '数字炸弹', summary: '轮流缩小范围，小心猜中炸弹。', icon: '💣',
        rule: '每轮在 1–100 中埋下一个数字。轮流猜数，按提示缩小范围，两端都可以猜。猜中炸弹时，其他玩家各得 1 分。每人轮流先猜一轮，总分最高者获胜，最高分相同则平局。',
        paint: paintBomb,
    }
}
