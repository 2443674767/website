import { cardPartyGames } from './party-cards.js'
import { boardPartyGames } from './party-boards.js'
import { numberPartyGames } from './party-numbers.js'
import { classicGroups } from './classic-table.js'
import './party.css'

export const partyGroups = [
    ['纸牌桌', cardPartyGames],
    ['棋盘桌', boardPartyGames],
    ['数字挑战', { ...numberPartyGames }]
]
for (const [name, entries] of classicGroups) {
    const group = partyGroups.find(([label]) => label === name)
    if (group) Object.assign(group[1], entries)
    else partyGroups.push([name, entries])
}
export const partyGames = Object.assign({}, ...partyGroups.map(([, games]) => games))

export function makePartyStage(game, stage, move) {
    const table = document.createElement('div')
    table.className = 'party-table'
    const scoreboard = document.createElement('ol')
    scoreboard.className = 'mp-scores'
    scoreboard.setAttribute('aria-label', '座位与得分')
    stage.append(table, scoreboard)
    let lastKey = ''
    return (state, canMove) => {
        const key = JSON.stringify([state?.revision, state?.players, state?.side, state?.detail, canMove])
        if (key === lastKey) return
        lastKey = key
        if (state?.detail != null) game.paint(table, state, canMove, move)
        else {
            const idle = document.createElement('div')
            idle.className = 'party-idle'
            const icon = document.createElement('strong')
            icon.setAttribute('aria-hidden', 'true')
            icon.textContent = game.icon
            const label = document.createElement('span')
            label.textContent = state ? '等待房主开局' : '创建或加入房间后就座'
            idle.append(icon, label)
            table.replaceChildren(idle)
        }
        const seats = Array.from({ length: state?.players || 0 }, (_, index) => {
            const side = index + 1
            const item = document.createElement('li')
            item.classList.toggle('current', state.status === 'playing' && state.turn === side)
            const name = document.createElement('span')
            name.textContent = '玩家 ' + side + (side === state.side ? '（你）' : '')
            const points = document.createElement('strong')
            if (state.status === 'waiting') points.textContent = '已就座'
            else if (state.game === 'ladders') points.textContent = state.scores[index] ? '第 ' + state.scores[index] + ' 格' : '起点'
            else points.textContent = (state.scores[index] || 0) + ' 分'
            item.append(name, points)
            return item
        })
        scoreboard.replaceChildren(...seats)
    }
}
