// Index the visible cell styles once so even the largest maze fits in a short message.
export function puzzleProgress(view, round, difficulty, steps) {
    const cols = view.cols || 1
    const board = { legend: [], rows: [], playable: [] }
    const legendIndex = new Map()
    // Certain losses reveal the answer after a challenge (e.g. mines or Sudoku).
    const cells = view.done && !view.won ? [] : view.cells || []
    cells.forEach((cell, i) => {
        const entry = [cell.text || '', cell.kind || '']
        const key = JSON.stringify(entry)
        if (!legendIndex.has(key)) {
            legendIndex.set(key, board.legend.length)
            board.legend.push(entry)
        }
        if (i % cols === 0) board.rows.push([])
        board.rows[board.rows.length - 1].push(legendIndex.get(key))
        if (cell.active && !view.done) board.playable.push(i)
    })
    return { round, difficulty: difficulty || 'standard', cols, board,
        actions: (view.done ? [] : view.actions || []).map(({ id, text }) => ({ id, text })),
        hint: view.message, steps, done: view.done, won: view.won }
}
