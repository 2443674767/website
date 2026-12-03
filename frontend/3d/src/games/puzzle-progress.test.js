import assert from 'node:assert/strict'
import test from 'node:test'
import { puzzleProgress } from './puzzle-progress.js'

test('advice shares only visible cell types, available actions and counters', () => {
    const view = { cols: 2, cells: [
        { text: '□', kind: 'covered', active: true, mine: true },
        { text: '□', kind: 'covered', active: true, mine: false },
        { text: '⚑', kind: 'marked' },
        { text: '1', kind: 'open' }
    ], actions: [{ id: 64, text: '标旗', key: 'f' }], seed: 55, message: '还可继续', done: false, won: false }
    const progress = puzzleProgress(view, 3, 'hard', 2)
    assert.deepEqual(progress, {
        round: 3, difficulty: 'hard', cols: 2, board: {
            legend: [['□', 'covered'], ['⚑', 'marked'], ['1', 'open']],
            rows: [[0, 0], [1, 2]], playable: [0, 1]
        }, actions: [{ id: 64, text: '标旗' }], hint: '还可继续', steps: 2, done: false, won: false
    })
    const loss = puzzleProgress({ ...view, done: true, cells: [{ text: '✹', kind: 'danger' }] }, 3, 'hard', 2)
    assert.deepEqual(loss.board, { legend: [], rows: [], playable: [] })
})
