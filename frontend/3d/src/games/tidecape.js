import { setGameAdviceSource } from './game-advice.js'
// Keep the 3D renderer out of the lobby until the visitor enters the race.
export function openTidecape(container) {
    let closed = false
    let game
    setGameAdviceSource(container, () => game?.progress() ?? null)
    const start = async () => {
        container.textContent = '正在载入潮岬环线…'
        try {
            const { mountTidecape } = await import('../race/tidecape/index.js')
            if (closed) return
            container.replaceChildren()
            game = mountTidecape(container)
            await game.ready
        } catch {
            if (closed) return
            game?.dispose()
            const retry = document.createElement('button')
            retry.textContent = '重新载入赛道'
            retry.onclick = start
            container.replaceChildren('赛道载入失败，请确认浏览器支持 WebGL。 ', retry)
        }
    }
    start()
    return () => { closed = true; game?.dispose() }
}
