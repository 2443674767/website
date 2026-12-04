import './lobby.css'
import { mountGameAdvice } from './game-advice.js'
import { mountGameRanks } from './rankings.js'
import { partyGames, partyGroups } from './party.js'
import { openTidecape } from './tidecape.js'
import tidecapeCover from './tidecape-cover.webp'
import { mountGomoku } from './gomoku.js'
import { mountPuzzle, soloPuzzles } from './puzzle-page.js'
import { mountSolo } from './solo.js'
import { mountMultiplayer } from './multiplayer.js'

const soloIds = ['tidecape', '2048', 'snake', 'memory', ...Object.keys(soloPuzzles)]
const games = {
    ...Object.fromEntries(Object.entries(soloPuzzles).map(([id, g]) => [id, [g.name, g.summary]])),
    ...Object.fromEntries(Object.entries(partyGames).map(([id, game]) => [id, [game.name, game.summary]])),
    tidecape: ['潮岬环线', '10 公里高山道具赛 · 单人或双人同屏'],
    gomoku: ['五子棋', '联网对弈 · 人机练习 · 同屏双人'],
    connect4: ['四子连珠', '双人 · 投入棋子，抢先连成四子。'],
    reversi: ['黑白棋', '双人 · 夹住对手棋子，翻转局势。'],
    dice: ['抢分骰子', '2–6 人 · 继续掷骰，还是收分？'],
    '2048': ['2048', '滑动数字方块，合成 2048。'],
    snake: ['贪吃蛇', '给小蛇指路，吃掉下一颗果实。'],
    memory: ['记忆翻牌', '翻开两张牌，找出相同图案。']
}

function preview(id) {
    if (soloPuzzles[id]) return '<div class="party-art party-art-1"><b>' + soloPuzzles[id].icon + '</b></div>'
    if (partyGames[id]) {
        const group = partyGroups.findIndex(([, games]) => Object.hasOwn(games, id))
        return '<div class="party-art party-art-' + group + '"><b>' + partyGames[id].icon + '</b></div>'
    }
    if (id === 'tidecape') return '<img class="race-cover" src="' + tidecapeCover + '" alt="" loading="lazy">'
    if (id === 'gomoku') {
        const stones = [[1,3],[1,4],[2,3],[2,4],[3,3],[3,2],[4,3],[4,2],[5,3]]
        return '<div class="board-art"><div class="grid-art">' + stones.map(([x,y], i) =>
            '<i class="stone s' + (i%2) + '" style="--x:'+x+';--y:'+y+'"></i>').join('') + '</div></div>'
    }
    if (id === 'connect4') {
        const pieces = '0000000000100000212000112210'
        const holes = Array.from(pieces, piece => '<i class="disc-' + piece + '"></i>')
        return '<div class="drop-art">' + holes.join('') + '</div>'
    }
    if (id === 'reversi') return '<div class="flip-art"><i></i><i></i><i></i><i></i></div>'
    if (id === 'dice') return '<div class="dice-art"><span>⚄</span><span>⚂</span></div>'
    if (id === '2048') return '<div class="numbers-art"><i>2</i><i>4</i><i>8</i><i>16</i></div>'
    if (id === 'snake') return '<div class="snake-art"><b></b><i></i></div>'
    return '<div class="cards-art"><i>✦</i><i>✦</i></div>'
}

const multiplayer = ['connect4', 'reversi', 'dice', ...Object.keys(partyGames)]
const app = document.querySelector('#app')
const inFlight = parent !== window && new URLSearchParams(location.search).get('embed') === 'flight'
if(inFlight) {
    const header = document.querySelector('.mast')
    header.querySelector('.brand').removeAttribute('href')
    const back = header.querySelector('.map-link')
    back.href = '#'
    back.textContent = '返回飞行'
    back.onclick = event => {
        event.preventDefault()
        parent.postMessage('return-to-world', location.origin)
    }
    window.addEventListener('keydown', event => {
        if(event.key === 'Escape' && !event.defaultPrevented && !document.querySelector('dialog[open]'))
            parent.postMessage('return-to-world', location.origin)
    })
    app.addEventListener('click', event => {
        const link = event.target.closest('a[href^="#"]')
        if(!link) return
        event.preventDefault()
        history.replaceState(null, '', link.href)
        render()
    })
}
let cleanup = () => {}

function cards(ids) {
    return '<div class="shelf">' + ids.map(id => `
        <a class="game-card" href="#${id}">
            <div class="card-scene scene-${id}" aria-hidden="true">${preview(id)}</div>
            <div class="card-caption"><h3>${games[id][0]}</h3><span aria-hidden="true">↗</span><p>${games[id][1]}</p></div>
        </a>`).join('') + '</div>'
}

function showLobby() {
    const url = new URL(location.href)
    if (url.searchParams.has('room')) {
        url.searchParams.delete('room')
        history.replaceState(null, '', url)
    }
    document.title = '小游戏厅 · 源大侠的小站'
    app.innerHTML = `
        <section class="lobby">
            <div class="lobby-toolbar">
                <h1>小游戏厅<span class="title-pixel" aria-hidden="true">✦</span></h1>
                <form class="quick-join">
                    <label for="quick-code">加入朋友的房间</label>
                    <div><input id="quick-code" type="text" inputmode="numeric" maxlength="4"
                        minlength="4" pattern="[0-9]{4}" placeholder="4 位数字" autocomplete="off" required>
                    <button>加入房间</button></div>
                    <p role="alert"></p>
                </form>
            </div>
            <a class="feature" href="#gomoku"><div class="feature-copy"><span class="feature-tag">双人联网</span><h2>五子棋</h2>
                <p>约朋友来一局，看谁先连成五子。</p><span class="feature-cta">进入棋桌 <span>→</span></span></div>
                <div class="feature-art" aria-hidden="true">${preview('gomoku')}</div></a>
            <p class="library-count">联机游戏 ${multiplayer.length+1} 款 · 单机游戏 ${soloIds.length} 款</p>
            <label class="library-filter">查找游戏 <input type="search" placeholder="游戏名称或玩法" autocomplete="off"></label>
            <nav class="party-jump" aria-label="选择游戏分类">
                ${['经典对局', ...partyGroups.map(([name]) => name), '单机游戏'].map((name, i) =>
                    '<button type="button" data-jump="' + i + '">' + name + '</button>').join('')}
            </nav>
            <h2 class="section-title" id="group-0">经典对局</h2>${cards(['connect4','reversi','dice'])}
            ${partyGroups.map(([name, entries], i) => '<h2 class="section-title" id="group-' + (i + 1) + '">' + name +
                ' <small>2–6 人联机</small></h2>' + cards(Object.keys(entries))).join('')}
            <h2 class="section-title" id="group-${partyGroups.length+1}">单机游戏 <small>独自游玩</small></h2>${cards(soloIds)}
        <p class="no-results" role="status" hidden>没有找到相符的游戏。</p>
        </section>`
    for (const button of app.querySelectorAll('[data-jump]')) {
        button.onclick = () => document.getElementById('group-' + button.dataset.jump)?.scrollIntoView()
    }
    const filter = app.querySelector('.library-filter input')
    filter.oninput = () => {
        const query = filter.value.trim().toLowerCase()
        const links = [...app.querySelectorAll('.feature, .game-card')]
        for (const link of links) {
            const id = link.hash.slice(1)
            link.hidden = ![id, ...games[id]].join(' ').toLowerCase().includes(query)
        }
        for (const heading of app.querySelectorAll('.section-title')) {
            const shelf = heading.nextElementSibling
            heading.hidden = shelf.hidden = !shelf.querySelector('a:not([hidden])')
            app.querySelector('[data-jump="' + heading.id.slice(6) + '"]').hidden = heading.hidden
        }
        app.querySelector('.no-results').hidden = links.some(link => !link.hidden)
    }
    const form = app.querySelector('form')
    const button = form.querySelector('button')
    const message = form.querySelector('[role="alert"]')
    const controller = new AbortController()
    form.onsubmit = async event => {
        event.preventDefault()
        if (button.disabled) return
        button.disabled = true
        message.textContent = ''
        const room = form.querySelector('input').value.trim()
        try {
            const response = await fetch('/api/world/arcade', {
                method: 'POST', headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ action: 'lookup', room }),
                signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)])
            })
            const result = await response.json()
            if (!response.ok) throw new Error(result.error || '查询房间失败，请重试。')
            if (!['gomoku', ...multiplayer].includes(result.game)) throw new Error('无法打开这款游戏，请刷新页面。')
            const url = new URL(location.href)
            url.searchParams.set('room', room)
            url.hash = result.game
            if(inFlight) history.replaceState(null, '', url)
            else history.pushState(null, '', url)
            render(room)
        } catch (error) {
            if (!controller.signal.aborted) message.textContent = error instanceof TypeError || error.name === 'TimeoutError'
                ? '连接中断，请检查网络后再试。' : error.message
        } finally {
            button.disabled = false
        }
    }
    return () => controller.abort()
}

function render(joinRoom = '') {
    cleanup()
    const id = location.hash.slice(1)
    if (Object.hasOwn(games, id)) {
        const [name] = games[id]
        document.title = name + ' · 小游戏厅'
        app.innerHTML = '<section class="game-page"><a class="back" href="#">← 小游戏厅</a><h1>'+name+'</h1><section class="game-ranks" aria-label="本游戏排行榜"></section><div class="game-advice"></div><div class="play-area"></div></section>'
        const root = app.querySelector('.play-area')
        const ranks = mountGameRanks(app.querySelector('.game-ranks'), id)
        const closeAdvice = mountGameAdvice(app.querySelector('.game-advice'), root, id)
        root.textContent = '正在打开游戏…'
        let closed = false, unmount = () => {}
        cleanup = () => { closed = true; closeAdvice(); ranks.dispose(); unmount() }
        // Establish the visitor cookie before an invite or a solo challenge enters a room.
        ranks.ready.then(() => {
            if (closed) return
            root.replaceChildren()
            if (id === 'tidecape') {
                root.classList.add('tidecape-stage')
                unmount = openTidecape(root)
            } else if (id === 'gomoku') unmount = mountGomoku(root, joinRoom)
            else if (multiplayer.includes(id)) unmount = mountMultiplayer(id, root, joinRoom)
            else if (soloPuzzles[id]) unmount = mountPuzzle(id, root)
            else unmount = mountSolo(id, root)
        })
    } else {
        cleanup = showLobby()
    }
    window.scrollTo(0, 0)
}
window.addEventListener('hashchange', () => render())
render()
