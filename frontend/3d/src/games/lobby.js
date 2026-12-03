import './lobby.css'
import { mountGomoku } from './gomoku.js'
import { mountSolo } from './solo.js'

const games = {
    gomoku: ['五子棋', '联网对弈 · 人机练习 · 同屏双人'],
    '2048': ['2048', '滑动数字方块，合成 2048。'],
    snake: ['贪吃蛇', '给小蛇指路，吃掉下一颗果实。'],
    memory: ['记忆翻牌', '翻开两张牌，找出相同图案。']
}

function preview(id) {
    if (id === 'gomoku') {
        const stones = [[1,3],[1,4],[2,3],[2,4],[3,3],[3,2],[4,3],[4,2],[5,3]]
        return '<div class="board-art"><div class="grid-art">' + stones.map(([x,y], i) =>
            '<i class="stone s' + (i%2) + '" style="--x:'+x+';--y:'+y+'"></i>').join('') + '</div></div>'
    }
    if (id === '2048') return '<div class="numbers-art"><i>2</i><i>4</i><i>8</i><i>16</i></div>'
    if (id === 'snake') return '<div class="snake-art"><b></b><i></i></div>'
    return '<div class="cards-art"><i>✦</i><i>✦</i></div>'
}

const app = document.querySelector('#app')
let cleanup = () => {}
function render() {
    cleanup()
    cleanup = () => {}
    const id = location.hash.slice(1)
    if (Object.hasOwn(games, id)) {
        const [name] = games[id]
        document.title = name + ' · 小游戏厅'
        app.innerHTML = '<section class="game-page"><a class="back" href="#">← 小游戏厅</a><h1>'+name+'</h1><div class="play-area"></div></section>'
        const root = app.querySelector('.play-area')
        cleanup = id === 'gomoku' ? mountGomoku(root) : mountSolo(id, root)
    } else {
        document.title = '小游戏厅 · 源大侠的小站'
        app.innerHTML = '<section class="lobby"><h1>小游戏厅<span class="title-pixel" aria-hidden="true">✦</span></h1>' +
            '<a class="feature" href="#gomoku"><div class="feature-copy"><span class="feature-tag">双人联网</span><h2>五子棋</h2><p>约朋友来一局，看谁先连成五子。</p><span class="feature-cta">进入棋桌 <span>→</span></span></div><div class="feature-art" aria-hidden="true">'+preview('gomoku')+'</div></a>' +
            '<h2 class="section-title">单人游戏</h2><div class="shelf">' +
            ['2048','snake','memory'].map(key => '<a class="game-card" href="#'+key+'"><div class="card-scene scene-'+key+'" aria-hidden="true">'+preview(key)+'</div><div class="card-caption"><h3>'+games[key][0]+'</h3><span aria-hidden="true">↗</span><p>'+games[key][1]+'</p></div></a>').join('') + '</div></section>'
    }
    window.scrollTo(0, 0)
}
window.addEventListener('hashchange', render)
render()
