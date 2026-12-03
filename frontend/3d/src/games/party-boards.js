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

export const boardPartyGames = {
    boxes: {
        name: '点格棋', summary: '轮流连线，围出属于自己的方格。', icon: '⊞',
        rule: '点击两点之间的虚线。画出方格的最后一条边得 1 分，并继续行动。一笔可以同时圈下两格。16 格全部占满后，高分者胜。', paint: paintBoxes
    },
    pairs: {
        name: '翻牌配对赛', summary: '记住水果的位置，抢先找到更多配对。', icon: '♧',
        rule: '每回合翻开两张牌。相同的水果组成一对，得 1 分并继续翻牌。不同的水果展示 3 秒后盖回，再由下一位翻牌。10 对配完后，高分者胜。', paint: paintPairs
    }
}
