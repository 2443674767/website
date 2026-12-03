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

function paintNim(stage, state, canMove, move) {
    const v = state?.detail || {}
    const heaps = v.heaps || [1, 3, 5, 7]
    const panel = surface(stage, 'nim', `
        <div class="pn-heaps" role="group" aria-label="选择要取石的一堆">` +
        [1, 2, 3, 4].map(n => '<button type="button" aria-pressed="false"><b>第 ' + n + ' 堆</b><span aria-hidden="true"></span><small></small></button>').join('') +
        `</div><form class="pn-actions"><label>取出数量<select required aria-label="取出石子的数量"></select></label>
        <button class="pn-primary">取石</button></form><p class="pn-note"></p>`)
    const buttons = Array.from(panel.querySelectorAll('.pn-heaps button'))
    const form = panel.querySelector('form'), select = panel.querySelector('select')
    const submit = form.querySelector('button')
    let heap = Number(panel.dataset.heap)
    if (!heaps[heap]) heap = heaps.findIndex(count => count > 0)
    function selectHeap(i) {
        heap = i
        panel.dataset.heap = i
        buttons.forEach((b, index) => b.setAttribute('aria-pressed', String(index === i)))
        const count = heaps[i] || 0
        if (select.options.length !== count) {
            const previous = select.selectedIndex
            select.replaceChildren(...Array.from({ length: count }, (_, j) => new Option((j + 1) + ' 颗', j + 1)))
            if (count) select.selectedIndex = Math.min(count - 1, Math.max(0, previous))
        }
        select.disabled = submit.disabled = !canMove || !count
    }
    buttons.forEach((button, index) => {
        const count = heaps[index]
        button.querySelector('small').textContent = count + ' 颗'
        const stones = button.querySelector('span')
        if (stones.children.length !== count) stones.replaceChildren(...Array.from({ length: count }, () => document.createElement('i')))
        button.disabled = !canMove || count === 0
        button.onclick = () => selectHeap(index)
    })
    selectHeap(heap)
    form.onsubmit = event => {
        event.preventDefault()
        if (canMove && heaps[heap]) move({ choice: 'take', x: heap, y: Number(select.value) })
    }
    panel.querySelector('.pn-note').textContent = v.last || ''
}

export const numberPartyGames = {
    numberbomb: {
        name: '数字炸弹', summary: '轮流缩小范围，小心猜中炸弹。', icon: '💣',
        rule: '每轮在 1–100 中埋下一个数字。轮流猜数，按提示缩小范围，两端都可以猜。猜中炸弹时，其他玩家各得 1 分。每人轮流先猜一轮，总分最高者获胜，最高分相同则平局。',
        paint: paintBomb,
    },
    nim: {
        name: '取石子', summary: '看准四堆石子，留下最后一手。', icon: '🪨',
        rule: '四堆石子各有 1、3、5、7 颗。按座位顺序，每次从一堆取走至少 1 颗，也可以整堆取走。拿走桌上最后一颗石子的人获胜。',
        paint: paintNim,
    }
}
