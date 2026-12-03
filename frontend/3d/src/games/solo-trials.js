const endpoint = '/api/world/arcade/trials'

async function request(data, timeout = 4500) {
    const response = await fetch(endpoint, {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(data), signal: AbortSignal.timeout(timeout),
    })
    if (!response.ok) {
        const error = new Error('挑战服务暂不可用')
        error.retryable = response.status >= 500
        throw error
    }
    return response.json()
}

export async function startTrial(game, difficulty) {
    const { id, seed, difficulty: issuedLevel } = await request({ action: 'start', game, difficulty }, 2500)
    if (difficulty && issuedLevel !== difficulty) throw new Error('挑战难度不匹配')
    if (!id) throw new Error('挑战尚未建立')
    let announced = false
    return {
        seed,
        async send(data) {
            const payload = { ...data, id }
            let reply
            try { reply = await request(payload) } catch (error) {
                if (error.retryable === false) throw error
                reply = await request(payload)
            }
            if (reply.ranked && !announced) {
                announced = true
                window.dispatchEvent(new CustomEvent('arcade-ranking-updated', { detail: game }))
            }
            return reply
        },
    }
}
