import './generated-puzzles/runtime.js'
import binary from './generated-puzzles/games.wasm?url'

let loading
export function loadPuzzleRuntime() {
    if (!loading) loading = (async () => {
        const go = new globalThis.Go()
        const response = await fetch(binary)
        if (!response.ok) throw new Error('无法读取游戏引擎')
        const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject)
        go.run(instance)
    })().catch(error => { loading = undefined; throw error })
    return loading
}
