import './game-advice.css'

// Each page reads its live view only when the player asks. The room server verifies
// seat tickets and supplies its own board, instead of trusting a browser snapshot.
const sources = new WeakMap()

export function setGameAdviceSource(root, readView) {
    sources.set(root, readView)
}

export function mountGameAdvice(panel, root, game) {
    panel.innerHTML = `<details class="advice-details"><summary>问 AI 游戏建议</summary>
        <form class="advice-form"><label>想问什么？<input maxlength="180" placeholder="根据当前局面，下一步可以怎么走？"></label>
        <button type="submit">获取建议</button></form>
        <p class="advice-status" role="status"></p><p class="advice-answer" aria-live="polite"></p></details>`
    const details = panel.querySelector('details'), form = panel.querySelector('form')
    const input = form.querySelector('input'), submit = form.querySelector('button')
    const status = panel.querySelector('.advice-status'), answer = panel.querySelector('.advice-answer')
    let request, reference, timer
    const read = () => sources.get(root)?.()

    function sameSession(a, b) {
        return b && a.room === b.room && a.token === b.token &&
            a.progress?.mode === b.progress?.mode && a.progress?.round === b.progress?.round
    }
    function sync() {
        if (!reference) return
        const now = read()
        if (!sameSession(reference, now)) {
            request?.abort()
            reference = null
            answer.textContent = ''
            status.textContent = '已切换对局，可重新询问。'
            return
        }
        if (!request && answer.textContent && JSON.stringify(reference.progress) !== JSON.stringify(now.progress)) {
            status.textContent = '局面已更新。下方是上一局面的建议，可再次询问。'
        }
    }
    details.ontoggle = () => {
        clearInterval(timer)
        if (details.open) {
            sync()
            timer = setInterval(sync, 1000)
        }
    }
    form.onsubmit = async e => {
        e.preventDefault()
        if (request) return
        const view = read()
        if (!view) { status.textContent = '请先入座或打开棋盘，再询问当前局面。'; return }
        const question = input.value.trim() || '根据当前局面，下一步可以怎么走？请解释原因。'
        const controller = new AbortController()
        reference = structuredClone(view)
        request = controller
        submit.disabled = true
        const timeout = setTimeout(() => controller.abort(), 56000)
        answer.textContent = ''
        status.textContent = '正在分析你的局面…'
        try {
            const response = await fetch('/api/world/arcade/advice', {
                method: 'POST', cache: 'no-store', credentials: 'same-origin',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ game, question, ...view }), signal: controller.signal
            })
            const data = await response.json()
            if (!reference || !sameSession(reference, read())) { sync(); return }
            if (!response.ok) throw new Error(data.error || '暂时无法获取建议，请稍后再试。')
            if (typeof data.answer !== 'string' || !data.answer.trim()) throw new Error('本次没有收到建议，请再试一次。')
            answer.textContent = data.answer
            status.textContent = data.round ? '仅你可见 · 第 ' + data.round + ' 局的建议' : '仅你可见 · 本次提问时的局面'
        } catch (err) {
            if (reference && sameSession(reference, read())) status.textContent = err.name === 'AbortError'
                ? '等待回答超时，请再试一次。' : err instanceof TypeError || err instanceof SyntaxError
                    ? '暂时连不上游戏小助理，请稍后重试。' : err.message
        } finally {
            clearTimeout(timeout)
            submit.disabled = false
            request = null
            if (reference) sync()
        }
    }
    return () => {
        reference = null
        request?.abort()
        clearInterval(timer)
        details.ontoggle = null
        sources.delete(root)
    }
}
