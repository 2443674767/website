import './classic-table.css'

const catalogs = import.meta.glob('./catalog/*.json', { eager: true, import: 'default' })

function element(tag, className, value) {
    const node = document.createElement(tag)
    node.className = className
    if (value != null) node.textContent = value
    return node
}

function paintClassic(stage, state, canMove, move) {
    const { text, board = [], grid, choices = [], cells = [] } = state.detail
    const panel = element('div', 'classic-table')
    panel.append(element('p', 'classic-message', text))
    const pick = (index, label, className) => {
        const button = element('button', className, label)
        button.type = 'button'
        button.disabled = !canMove
        button.onclick = () => move({ x: index })
        return button
    }
    if (board.length) {
        const rack = element('div', grid ? 'classic-grid' : 'classic-rack')
        rack.setAttribute('role', 'group')
        rack.setAttribute('aria-label', '桌面')
        if (grid) rack.style.setProperty('--columns', grid)
        const targets = new Map(cells.map((cell, index) => [cell, index]))
        board.forEach((value, cell) => {
            const index = targets.get(cell)
            const tile = index == null ? element('span', 'classic-piece', value) : pick(index, value, 'classic-piece')
            if (index != null) tile.setAttribute('aria-label', choices[index])
            rack.append(tile)
        })
        panel.append(rack)
    }
    if (choices.length) {
        const actions = element('div', 'classic-actions')
        actions.setAttribute('role', 'group')
        actions.setAttribute('aria-label', '可选行动')
        choices.forEach((label, index) => actions.append(pick(index, label, 'classic-choice')))
        if (cells.length && choices.length > 8) {
            const details = document.createElement('details')
            details.append(element('summary', '', '按名称选择行动'), actions)
            panel.append(details)
        } else panel.append(actions)
    }
    stage.replaceChildren(panel)
}

export const classicGroups = []
for (const [path, data] of Object.entries(catalogs)) {
    const id = path.split('/').pop().replace(/\.json$/, '')
    let group = classicGroups.find(([name]) => name === data.group)
    if (!group) {
        group = [data.group, {}]
        classicGroups.push(group)
    }
    group[1][id] = { ...data, rule: data.rules, paint: paintClassic }
}
