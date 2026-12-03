export function slide(board, direction) {
    const result = Array(16).fill(0)
    let points = 0
    for (let line = 0; line < 4; line++) {
        const vertical = direction === 'up' || direction === 'down'
        const positions = [0, 1, 2, 3].map(step => vertical ? step * 4 + line : line * 4 + step)
        if (direction === 'down' || direction === 'right') positions.reverse()
        const numbers = positions.map(index => board[index]).filter(Boolean)
        let write = 0
        for (let read = 0; read < numbers.length; read++) {
            let value = numbers[read]
            if (value === numbers[read + 1]) {
                value *= 2
                points += value
                read++
            }
            result[positions[write++]] = value
        }
    }
    return { board: result, points }
}

const offsets = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] }

export function advanceSnake(body, heading, food, side) {
    const [dx, dy] = offsets[heading]
    const x = body[0] % side + dx
    const y = Math.floor(body[0] / side) + dy
    if (x < 0 || x >= side || y < 0 || y >= side) return null
    const next = y * side + x
    const remaining = next === food ? body : body.slice(0, -1)
    return remaining.includes(next) ? null : [next, ...remaining]
}

export function trialPicker(seed) {
    if (seed == null) return limit => Math.floor(Math.random() * limit)
    let state = seed >>> 0
    return limit => {
        state = (Math.imul(state, 1664525) + 1013904223) >>> 0
        return Math.floor(state * limit / 4294967296)
    }
}

export function freeSquare(occupied, side, pick = trialPicker()) {
    const taken = new Set(occupied)
    const free = []
    for (let index = 0; index < side * side; index++) {
        if (!taken.has(index)) free.push(index)
    }
    return free.length ? free[pick(free.length)] : null
}

export function shufflePairs(count) {
    const deck = Array.from({ length: count * 2 }, (_, i) => i % count)
    for (let i = deck.length - 1; i > 0; i--) {
        const j = Math.floor(Math.random() * (i + 1))
        ;[deck[i], deck[j]] = [deck[j], deck[i]]
    }
    return deck
}
