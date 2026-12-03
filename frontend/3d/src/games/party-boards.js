import './party-boards.css'

const faces = [
    [], ['🍋', '柠檬'], ['🍒', '樱桃'], ['🍉', '西瓜'], ['🍇', '葡萄'], ['🍎', '苹果'],
    ['🍊', '橙子'], ['🍌', '香蕉'], ['🍐', '梨'], ['🍓', '草莓'], ['🍑', '桃子']
]
const dieFaces = ['','⚀','⚁','⚂','⚃','⚄','⚅']

function element(tag, className, text) {
    const el = document.createElement(tag)
    el.className = className
    if (text != null) el.textContent = text
    return el
}

function makeGrid(stage, label, game) {
    const grid = element('div', 'pb-grid pb-' + game)
    grid.setAttribute('role', 'group')
    grid.setAttribute('aria-label', label)
    stage.replaceChildren(grid)
    return grid
}

function updateButton(button, label, enabled, action) {
    button.type = 'button'
    button.setAttribute('aria-label', label)
    button.setAttribute('aria-disabled', String(!enabled))
    button.onclick = enabled ? action : null
}

function gridCoord(x, y) {
    return String.fromCharCode(65 + x) + (y + 1)
}

function paintBoxes(stage, state, canMove, move) {
    let grid = stage.querySelector('.pb-boxes')
    if (!grid) {
        grid = makeGrid(stage, '点格棋盘', 'boxes')
        for (let y = 0; y < 9; y++) {
            for (let x = 0; x < 9; x++) {
                const edge = (x + y) % 2 === 1
                const type = edge ? (x % 2 ? 'edge pb-horizontal' : 'edge pb-vertical') : (x % 2 ? 'cell' : 'dot')
                grid.append(element(edge ? 'button' : 'span', 'pb-' + type))
            }
        }
    }
    state.detail.cells.forEach((side, index) => {
        const x = index % 9, y = Math.floor(index / 9)
        const node = grid.children[index]
        node.dataset.seat = side
        if ((x + y) % 2 === 1) {
            const a = gridCoord(Math.floor(x / 2), Math.floor(y / 2))
            const b = gridCoord(Math.ceil(x / 2), Math.ceil(y / 2))
            updateButton(node, a + ' 到 ' + b + (side ? '，玩家 ' + side + ' 已连线' : '，可连线'), canMove && !side, () => move({ x, y }))
        } else if (x % 2 === 1) {
            node.textContent = side || ''
            if (side) node.setAttribute('aria-label', '玩家 ' + side + ' 占领此格')
        }
    })
}

function paintPairs(stage, state, canMove, move) {
    let grid = stage.querySelector('.pb-pairs')
    if (!grid) {
        grid = makeGrid(stage, '水果配对牌桌', 'pairs')
        for (let i = 0; i < 20; i++) {
            const button = element('button', 'pb-card')
            button.append(element('span', 'pb-card-art'), element('small', 'pb-card-label'))
            grid.append(button)
        }
        const note = element('p', 'pb-note')
        note.setAttribute('role', 'status')
        stage.append(note)
    }
    const { faces: visible, owners, showingMiss } = state.detail
    visible.forEach((face, index) => {
        const x = index % 5, y = Math.floor(index / 5)
        const coord = gridCoord(x, y), side = owners[index]
        const button = grid.children[index]
        button.dataset.seat = side
        button.classList.toggle('pb-faceup', !!face)
        button.firstChild.textContent = face ? faces[face][0] : '✦'
        button.lastChild.textContent = side ? 'P' + side : coord
        const card = face ? faces[face][1] : '盖牌'
        updateButton(button, coord + '，' + card + (side ? '，玩家 ' + side + ' 已配对' : ''), canMove && !showingMiss && !face, () => move({ x, y }))
    })
    const note = stage.querySelector('.pb-note')
    const open = visible.some((face, i) => face && !owners[i])
    note.textContent = showingMiss ? '两张图案不同，3 秒后盖牌。' : state.status !== 'playing' ? '所有水果都已配对。' :
        '玩家 ' + state.turn + (open ? ' 正在选择第二张牌。' : ' 选择第一张牌。')
}

function paintLadders(stage, state, canMove, move) {
    let grid = stage.querySelector('.pb-ladders')
    if (!grid) {
        grid = makeGrid(stage, '蛇梯棋盘，从左下向右起步', 'ladders')
        for (let row = 5; row >= 0; row--) {
            for (let col = 0; col < 6; col++) {
                const number = row * 6 + (row % 2 ? 6 - col : col + 1)
                const destination = state.detail.jumps[number]
                const cell = element('div', 'pb-space')
                cell.dataset.number = number
                if (destination) cell.classList.add(destination > number ? 'pb-up' : 'pb-down')
                if (number === 36) cell.classList.add('pb-goal')
                const jump = destination ? (destination > number ? '↗' : '↘') + destination : number === 36 ? '终' : ''
                cell.append(element('b', 'pb-number', number), element('span', 'pb-jump', jump), element('span', 'pb-pawns'))
                grid.append(cell)
            }
        }
        const start = element('div', 'pb-start')
        start.append(element('b', '', '起点'), element('span', 'pb-pawns'))
        const note = element('p', 'pb-note')
        note.setAttribute('role', 'status')
        stage.append(start, note, element('button', 'pb-roll'))
    }
    const { jumps, lastSide, from, landing, end } = state.detail
    const tokens = new Map()
    state.scores.forEach((square, i) => {
        if (!tokens.has(square)) tokens.set(square, [])
        tokens.get(square).push(i + 1)
    })
    for (const cell of [...grid.children, stage.querySelector('.pb-start')]) {
        const square = Number(cell.dataset.number || 0)
        const players = tokens.get(square) || []
        const pawns = players.map(side => {
            const pawn = element('span', 'pb-pawn', side)
            pawn.dataset.seat = side
            pawn.setAttribute('aria-label', '玩家 ' + side)
            return pawn
        })
        cell.querySelector('.pb-pawns').replaceChildren(...pawns)
        const jump = jumps[square]
        const label = (square ? '第 ' + square + ' 格' : '起点') + (jump ? (jump > square ? '，爬梯至 ' : '，遇蛇滑至 ') + jump : '')
        cell.setAttribute('aria-label', label + (players.length ? '，玩家 ' + players.join('、') : ''))
    }
    const note = stage.querySelector('.pb-note')
    note.textContent = lastSide ? '玩家 ' + lastSide + ' 掷出 ' + state.die + ' 点，从' + (from ? '第 ' + from + ' 格' : '起点') + '走到第 ' + landing + ' 格' +
        (end !== landing ? (end > landing ? '，顺梯爬到 ' : '，遇蛇滑到 ') + end + ' 格。' : '。') : '全员从起点出发。'
    const roll = stage.querySelector('.pb-roll')
    roll.textContent = (dieFaces[state.die] || '⚄') + '　掷骰子'
    updateButton(roll, '掷骰子前进', canMove, () => move({ choice: 'roll' }))
}

export const boardPartyGames = {
    boxes: {
        name: '点格棋', summary: '轮流连线，围出属于自己的方格。', icon: '⊞',
        rule: '点击两点之间的虚线。画出方格的最后一条边得 1 分，并继续行动。一笔可以同时圈下两格。16 格全部占满后，高分者胜。', paint: paintBoxes
    },
    pairs: {
        name: '翻牌配对赛', summary: '记住水果的位置，抢先找到更多配对。', icon: '♧',
        rule: '每回合翻开两张牌。相同的水果组成一对，得 1 分并继续翻牌。不同的水果展示 3 秒后盖回，再由下一位翻牌。10 对配完后，高分者胜。', paint: paintPairs
    },
    ladders: {
        name: '蛇梯棋', summary: '掷骰前进，爬梯抄近路，遇蛇往回滑。', icon: '⚄',
        rule: '轮流掷一枚骰子，按点数前进。落在绿格沿梯上升，落在橙格顺蛇滑落，箭头标出目的地。最先到达或越过第 36 格的人获胜。', paint: paintLadders
    }
}
