import test from 'node:test'
import assert from 'node:assert/strict'
import * as rules from './solo-rules.js'

test('2048 combines each tile only once and awards the sum of newly merged tiles', () => {
    const board = [2, 2, 2, 2, 2, 0, 2, 4, 0, 0, 0, 0, 0, 0, 0, 0]
    const { board: moved, points } = rules.slide(board, 'left')
    assert.deepEqual(moved.slice(0, 8), [4, 4, 0, 0, 4, 4, 0, 0])
    assert.equal(points, 12)
    assert.equal(board[0], 2)
})

test('2048 can merge upward, downward or to the right', () => {
    const board = [2, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0]
    assert.deepEqual(rules.slide(board, 'up').board.filter((_, i) => i % 4 === 0), [4, 4, 0, 0])
    assert.deepEqual(rules.slide(board, 'down').board.filter((_, i) => i % 4 === 0), [0, 0, 4, 4])
    assert.deepEqual(rules.slide(board, 'right').board.slice(0, 4), [0, 0, 0, 2])
})

test('a snake can move into its vacating tail but cannot cross a wall or its body', () => {
    const body = [1, 2, 6, 5]
    assert.deepEqual(rules.advanceSnake(body, 'down', 8, 4), [5, 1, 2, 6])
    assert.equal(rules.advanceSnake(body, 'right', 8, 4), null)
    assert.equal(rules.advanceSnake([3, 2], 'right', 8, 4), null)
    assert.deepEqual(rules.advanceSnake([5, 4], 'down', 9, 4), [9, 5, 4])
})

test('food occupies a free square and a full board ends the snake game', () => {
    assert.equal(rules.freeSquare([0, 1, 3], 2), 2)
    assert.equal(rules.freeSquare([0, 1, 2, 3], 2), null)
})

test('memory shuffles two copies of each symbol for every round', () => {
    assert.deepEqual(rules.shufflePairs(4).sort((a, b) => a - b), [0, 0, 1, 1, 2, 2, 3, 3])
})

test('ranked 2048 traces use the same seeded spawns and final score as server replay', () => {
    const trace = 'RRRRRRRLRRRRLRRRRRLRRRRRRRLRLRRRRRLURRLRLRRRRURRRRRLR'
    const directions = { R: 'right', L: 'left', U: 'up', D: 'down' }
    const pick = rules.trialPicker(0)
    let board = Array(16).fill(0), score = 0
    function spawn() {
        const free = board.map((n, i) => n ? -1 : i).filter(i => i >= 0)
        board[free[pick(free.length)]] = pick(10) < 9 ? 2 : 4
    }
    spawn()
    spawn()
    for (const action of trace) {
        const next = rules.slide(board, directions[action])
        assert.notDeepEqual(board, next.board)
        board = next.board
        score += next.points
        spawn()
    }
    assert.equal(score, 272)
    for (const direction of Object.values(directions)) assert.deepEqual(rules.slide(board, direction).board, board)
})
