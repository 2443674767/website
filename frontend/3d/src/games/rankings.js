import './rankings.css'

const endpoint = '/api/world/arcade/ranks'

function textNode(tag, value, className = '') {
    const node = document.createElement(tag)
    node.textContent = value
    node.className = className
    return node
}

function scoreLabel(game, value) {
    if (game === 'tidecape') return (value / 1000).toFixed(3) + ' 秒'
    if (game === 'memory') return value + ' 步'
    return value + ' 分'
}

export function mountGameRanks(root, game) {
    root.innerHTML = `<div class="rank-heading"><h2>历史前三</h2><button class="rank-more" type="button" aria-expanded="false">查看排行榜</button></div>
        <ol class="rank-podium" aria-label="历史前三名"></ol>
        <div class="rank-expanded" hidden>
            <p class="rank-metric"></p><ol class="rank-list" aria-label="历史排名"></ol><p class="rank-me"></p>
            <form class="rank-form"><label>我的昵称<input name="nickname" required maxlength="32" autocomplete="nickname"></label>
            <label class="rank-edit-message" hidden>我的上榜留言<textarea name="message" maxlength="160" rows="2" placeholder="给下一位挑战者留句话"></textarea></label>
            <button type="submit">保存</button></form>
        </div><p class="rank-status" role="status"></p>`
    const get = selector => root.querySelector(selector)
    const more = get('.rank-more'), expanded = get('.rank-expanded'), form = get('form')
    const nickname = form.elements.nickname, message = form.elements.message
    const status = get('.rank-status')
    const lifetime = new AbortController()
    let sequence = 0, dirtyName = false, dirtyMessage = false, lastRank = 0, saving = false
    function paint(data) {
        const rows = data.entries || []
        const podium = get('.rank-podium')
        podium.replaceChildren(...rows.slice(0, 3).map(entry => {
            const card = document.createElement('li')
            const heading = textNode('div', '', 'rank-card-title')
            heading.append(textNode('b', '#' + entry.rank), textNode('strong', entry.nickname))
            card.append(heading, textNode('small', scoreLabel(game, entry.score)))
            if (entry.message) card.append(textNode('p', entry.message, 'rank-quote'))
            return card
        }))
        if (!rows.length) podium.append(textNode('li', '还没有成绩，首场完赛后即可上榜。', 'rank-empty'))
        get('.rank-metric').textContent = data.metric
        get('.rank-list').replaceChildren(...rows.map(entry => {
            const row = document.createElement('li')
            row.append(textNode('b', String(entry.rank)), textNode('span', entry.nickname), textNode('strong', scoreLabel(game, entry.score)))
            return row
        }))
        lastRank = data.me?.rank || 0
        get('.rank-me').textContent = lastRank ? '我的排名　#' + lastRank + '　' + scoreLabel(game, data.me.score) : '我的成绩尚未上榜'
        if (!dirtyName) nickname.value = data.me?.nickname || ''
        if (!dirtyMessage) message.value = data.me?.message || ''
        get('.rank-edit-message').hidden = !(lastRank >= 1 && lastRank <= 3)
    }
    async function request(body) {
        const n = ++sequence
        try {
            const response = await fetch(endpoint + (body ? '' : '?game=' + encodeURIComponent(game)), {
                method: body ? 'POST' : 'GET', cache: 'no-store', credentials: 'same-origin',
                headers: body ? { 'Content-Type': 'application/json' } : {},
                body: body ? JSON.stringify(body) : undefined,
                signal: AbortSignal.any([lifetime.signal, AbortSignal.timeout(body ? 6500 : 3000)])
            })
            const data = await response.json()
            if (n !== sequence || lifetime.signal.aborted) return
            if (!response.ok) throw new Error(data.error || '排行榜暂时无法读取')
            if (body) dirtyName = dirtyMessage = false
            paint(data)
            status.textContent = body ? '已保存' : ''
        } catch (error) {
            if (n !== sequence || lifetime.signal.aborted) return
            status.textContent = error instanceof TypeError || error.name === 'TimeoutError' || error.name === 'SyntaxError'
                ? '暂时连不上排行榜，可继续游戏。' : error.message
        }
    }
    more.onclick = () => {
        expanded.hidden = !expanded.hidden
        more.setAttribute('aria-expanded', String(!expanded.hidden))
        more.textContent = expanded.hidden ? '查看排行榜' : '收起排行榜'
        if (!expanded.hidden && !saving) request()
    }
    nickname.oninput = () => { dirtyName = true }
    message.oninput = () => { dirtyMessage = true }
    form.onsubmit = async event => {
        event.preventDefault()
        if (saving) return
        const name = nickname.value.trim(), note = message.value.trim()
        if (!name || Array.from(name).length > 16 || (dirtyMessage && Array.from(note).length > 80)) {
            status.textContent = '昵称限 1–16 字，留言最多 80 字。'
            return
        }
        saving = true
        const save = form.querySelector('button')
        save.disabled = true
        const body = { game, nickname: name }
        if (lastRank >= 1 && lastRank <= 3 && dirtyMessage) body.message = note
        await request(body)
        save.disabled = saving = false
    }
    const refresh = () => { if (!saving && !document.hidden) return request() }
    const updated = e => { if (e.detail === game && !saving) request() }
    window.addEventListener('arcade-ranking-updated', updated, { signal: lifetime.signal })
    const timer = setInterval(refresh, 20000)
    return { ready: request(), dispose() { lifetime.abort(); clearInterval(timer) } }
}
