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

function paintBox(stage, state, canMove, move) {
    const v = state?.detail || {}
    const open = v.open ?? 511, [first, second] = v.dice || [0, 0]
    const panel = surface(stage, 'box', `
        <div class="pn-throw"><span class="pn-dice" aria-hidden="true"></span><strong></strong></div>
        <div class="pn-tiles" role="group" aria-label="选择要关闭的门牌">` +
        Array.from({ length: 9 }, (_, i) => '<button type="button">' + (i + 1) + '</button>').join('') +
        `</div><div class="pn-actions"><button type="button" class="pn-primary pn-roll">掷骰</button>
        <button type="button" class="pn-primary pn-close"></button></div><p class="pn-note"></p>`)
    const key = [state?.room, state?.turn, open, first, second].join('/')
    if (key !== panel.dataset.roll) {
        panel.dataset.roll = key
        panel.dataset.selected = '0'
    }
    const target = first + second
    const buttons = Array.from(panel.querySelectorAll('.pn-tiles button'))
    const roll = panel.querySelector('.pn-roll'), close = panel.querySelector('.pn-close')
    const nextDice = open >> 6 ? '双骰' : '单骰'
    const ended = state?.status === 'won' || state?.status === 'draw'
    const faces = ['⚀', '⚁', '⚂', '⚃', '⚄', '⚅']
    panel.querySelector('.pn-dice').textContent = first ? [first, second].filter(Boolean).map(n => faces[n - 1]).join(' ') : '⚄'
    panel.querySelector('.pn-throw strong').textContent = ended ? '本局已结束' : first ? '需关 ' + target + ' 点' : '本次掷' + nextDice
    roll.textContent = '掷' + nextDice
    roll.hidden = !!first || ended
    roll.disabled = !canMove
    roll.onclick = () => move({ choice: 'roll' })
    close.hidden = !first || ended
    close.onclick = () => move({ choice: 'close', x: Number(panel.dataset.selected) })
    function selectTiles(mask) {
        panel.dataset.selected = mask
        let sum = 0
        buttons.forEach((button, i) => {
            const bit = 1 << i, available = !!(open & bit), selected = !!(mask & bit)
            if (selected) sum += i + 1
            button.dataset.open = available
            button.setAttribute('aria-label', (i + 1) + ' 号门，' + (available ? '开' : '已关'))
            button.setAttribute('aria-pressed', String(selected))
            button.disabled = !canMove || !first || !available
            button.onclick = () => selectTiles(Number(panel.dataset.selected) ^ bit)
        })
        close.textContent = '关门（' + sum + ' / ' + target + '）'
        close.disabled = !canMove || sum !== target || !first
    }
    selectTiles(Number(panel.dataset.selected))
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
    },
    shutbox: {
        name: '数字关门', summary: '掷出点数，挑选门牌凑成总和。', icon: '🎲',
        rule: '每人各玩一轮。从 1–9 号门全开起步，掷双骰后选择一组开着的门牌，使数字之和等于点数，关门后继续掷骰。7、8、9 号门全部关闭后改掷单骰。无组合可关或关完全部门牌时交棒。关掉的门牌数字之和就是得分，最高分获胜，同分并列最高则平局。',
        paint: paintBox,
    }
}
