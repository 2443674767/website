import {openGarage} from '../garage/ui.js'
document.querySelector('[data-garage]').onclick=openGarage
const embedded = window.parent !== window
const rc = new URLSearchParams(location.search).get('mode') === 'rc'
if (embedded) {
    document.querySelector('[data-return]').textContent = '← 返回驾驶'
    document.querySelector('[data-chooser]').hidden = false
    function returnToMap() { parent.postMessage('return-to-world', location.origin) }
    document.querySelector('[data-return]').onclick = event => {
        event.preventDefault()
        returnToMap()
    }
    window.addEventListener('keydown', event => {
        if (event.key === 'Escape') { event.preventDefault(); returnToMap() }
    })
    // Keep the browser Back button pointed at the retained world, even after
    // switching games or starting another multiplayer room inside the frame.
    document.addEventListener('click', event => {
        const link = event.target.closest('[data-mode], #again')
        if (link) { event.preventDefault(); location.replace(link.href) }
    })
}
async function loadGame() {
    const loading = document.querySelector('[data-loading]')
    try {
        if (new URLSearchParams(location.search).get('mode') === 'mountain') await import('./mountain.js')
        else if (rc) await import('./rc.js')
        else await import('./race.js')
        document.querySelector('main').hidden = false
        loading.remove()
    } catch {
        loading.textContent = '赛道加载失败，请刷新后重试。'
    }
}
loadGame()
