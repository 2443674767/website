import './party-cards.css'

const ranks = ['A', '2', '3', '4', '5', '6', '7', '8', '9', '10', 'J', 'Q', 'K']
const suits = ['♠', '♥', '♦', '♣']
const suitNames = ['黑桃', '红桃', '方块', '梅花']

function element(tag, className, text) {
    const node = document.createElement(tag)
    node.className = className
    if (text !== undefined) node.textContent = text
    return node
}

function button(className, text, action) {
    const node = element('button', className, text)
    node.type = 'button'
    node.onclick = action
    return node
}

function face(card, play) {
    const node = play ? button('pc-face pc-play', undefined, play) : element('span', 'pc-face')
    const joker = card === 52
    const suit = Math.floor(card / 13)
    const rank = joker ? '鬼' : ranks[card % 13]
    const symbol = joker ? '★' : suits[suit]
    const name = joker ? '鬼牌' : suitNames[suit] + ' ' + rank
    node.setAttribute('aria-label', play ? '打出' + name : name)
    if (!play) node.setAttribute('role', 'img')
    if (suit === 1 || suit === 2) node.classList.add('pc-red')
    if (joker) node.classList.add('pc-joker')
    const index = element('b', 'pc-index', rank)
    const pip = element('span', 'pc-pip', symbol)
    index.setAttribute('aria-hidden', 'true')
    pip.setAttribute('aria-hidden', 'true')
    node.append(index, pip)
    return node
}

function choice(label, options) {
    const field = element('label', 'pc-select', label)
    const select = element('select', '')
    for (const [value, name] of options) {
        const option = element('option', '', name)
        option.value = value
        select.append(option)
    }
    field.append(select)
    return { field, select }
}

function table(stage, state) {
    const panel = element('div', 'pc-table')
    const detail = state.detail
    const countList = element('ul', 'pc-counts')
    countList.setAttribute('aria-label', '各座位剩余手牌')
    detail.counts.forEach((count, index) => {
        const item = element('li', index + 1 === state.turn ? 'pc-current' : '', (index + 1) + ' 号 · ' + count + ' 张')
        countList.append(item)
    })
    const message = element('p', 'pc-message', detail.message)
    panel.append(countList, message)
    stage.replaceChildren(panel)
    return panel
}

function hand(panel, cards, playCard) {
    const title = element('h3', 'pc-title', '我的手牌')
    const rack = element('div', 'pc-rack')
    for (const card of cards) rack.append(face(card, playCard?.(card)))
    if (!cards.length) rack.append(element('span', 'pc-empty', '手牌已出完'))
    panel.append(title, rack)
}

function paintEights(stage, state, canMove, move) {
    const panel = table(stage, state)
    const d = state.detail
    const discard = element('div', 'pc-discard')
    const info = element('div', 'pc-discard-info')
    info.append(element('b', '', '接 ' + suits[d.suit] + ' ' + suitNames[d.suit]), element('small', '', '牌堆剩余 ' + d.stock + ' 张'))
    discard.append(face(d.top), info)
    panel.append(discard)

    const matches = card => card % 13 === 7 || card % 13 === d.top % 13 || Math.floor(card / 13) === d.suit
    const wildSuit = choice('出 8 后接', suitNames.map((name, i) => [i, suits[i] + ' ' + name]))
    wildSuit.select.value = String(d.suit)
    if (canMove && d.hand.some(c => c % 13 === 7)) panel.append(wildSuit.field)
    hand(panel, d.hand, card => {
        if (!canMove || !matches(card)) return undefined
        return () => move(card % 13 === 7 ? { choice: 'play', x: card, y: Number(wildSuit.select.value) } : { choice: 'play', x: card })
    })
    if (canMove && !d.hand.some(matches)) {
        panel.append(button('pc-action', d.stock ? '摸一张并结束回合' : '无牌可接 · 跳过', () => move({ choice: 'draw' })))
    }
}

function paintMaid(stage, state, canMove, move) {
    const panel = table(stage, state)
    const d = state.detail
    if (state.status === 'playing' && canMove) {
        let target = state.side % d.counts.length
        while (!d.counts[target]) target = (target + 1) % d.counts.length
        panel.append(element('h3', 'pc-title', '从玩家 ' + (target + 1) + ' 的手牌中抽一张'))
        const backs = element('div', 'pc-rack')
        for (let slot = 0; slot < d.counts[target]; slot++) {
            const back = button('pc-back', String(slot + 1), () => move({ choice: 'take', x: slot }))
            back.setAttribute('aria-label', '抽第 ' + (slot + 1) + ' 张暗牌')
            backs.append(back)
        }
        panel.append(backs)
    }
    hand(panel, d.hand)
}

function paintFish(stage, state, canMove, move) {
    const panel = table(stage, state)
    const d = state.detail
    panel.append(element('p', 'pc-stock', '鱼池剩余 ' + d.stock + ' 张'))
    if (canMove) {
        const opponents = d.counts.flatMap((count, i) => count && i + 1 !== state.side ? [[i + 1, '玩家 ' + (i + 1)]] : [])
        const target = choice('向谁要牌', opponents)
        const controls = element('div', 'pc-ask')
        controls.append(target.field)
        const options = [...new Set(d.hand.map(card => card % 13))].sort((a, b) => a - b)
        const rank = choice('要什么点数', options.map(r => [r, ranks[r]]))
        controls.append(rank.field, button('pc-action', '要牌', () => move({ choice: 'ask', x: Number(target.select.value), y: Number(rank.select.value) })))
        panel.append(controls)
    }
    hand(panel, d.hand)
    const books = d.books.flatMap((set, i) => set?.length ? ['玩家 ' + (i + 1) + '：' + set.map(r => ranks[r]).join('、')] : [])
    if (books.length) {
        panel.append(element('h3', 'pc-title', '已集齐的点数'))
        const list = element('ul', 'pc-books')
        for (const entry of books) list.append(element('li', '', entry))
        panel.append(list)
    }
}

export const cardPartyGames = {
    crazy8: {
        name: '疯狂八点', summary: '接花色或点数，用 8 换花色，先出完手牌获胜。', icon: '8♣',
        rule: '每回合出一张与桌面同花色或同点数的牌。8 可以随时打出并指定花色。没有合适的牌就摸一张并交棒。先出完手牌获胜。牌堆空后一圈都无法出牌时，剩余点数最低者胜，A 算 1，花牌算 10，8 算 50。',
        paint: paintEights
    },
    oldmaid: {
        name: '抽鬼牌', summary: '从下家手里抽一张，凑齐对子，看看谁留下鬼牌。', icon: '♠',
        rule: '52 张牌中加入一张鬼牌。同点数的两张牌自动成对移出。轮流从下一位有牌的玩家手中抽一张，拿牌后重新打乱自己的手牌。越早出完手牌排名越高，同一步出完并列。最后留下鬼牌的玩家垫底。',
        paint: paintMaid
    },
    gofish: {
        name: '钓鱼要牌', summary: '问对手要牌，集齐四张同点数的牌得一分。', icon: '4♦',
        rule: '向一名有手牌的对手询问自己持有的点数。对方须交出该点数的所有牌，你可以继续要牌。问空时去鱼池摸一张，钓中所问点数也能继续。四张同点数算一组，手牌清空时自动补一张。收完牌组或池空后连续一圈问空即结算，组数最多者胜。',
        paint: paintFish
    }
}
