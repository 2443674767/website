import { newRoomTicket } from './room-ticket.js'
import './room-social.css'

const reactions = [['👍','赞'],['🎉','庆祝'],['😄','微笑'],['🤔','思考'],['👏','鼓掌'],['💪','加油']]

export function mountRoomSocial(root, send) {
    const panel = document.createElement('section')
    panel.className = 'room-social'
    panel.setAttribute('aria-label', '房间互动')
    panel.hidden = true
    panel.innerHTML = `<div class="room-again" hidden><strong>同房再战</strong>
        <p class="room-ready" role="status"></p><button type="button" class="room-rematch">再来一局</button></div>
        <h3>房间聊天</h3><p class="room-chat-seat"></p>
        <ol class="room-messages" role="log" aria-label="聊天记录" aria-live="polite" aria-relevant="additions"></ol>
        <form class="room-chat-form"><label>消息<input autocomplete="off" maxlength="280" placeholder="给同房玩家发消息" required></label>
        <button type="submit">发送</button></form><div class="room-emoji" role="group" aria-label="快捷表情"></div>
        <p class="room-send-note" role="status"></p>`
    root.append(panel)
    const get = selector => panel.querySelector(selector)
    const form = get('form'), field = get('input'), list = get('ol'), note = get('.room-send-note')
    const rematch = get('.room-rematch')
    let state = null, seen = 0, retry = null, sending = false
    for (const [emoji, label] of reactions) {
        const button = document.createElement('button')
        button.type = 'button'
        button.textContent = emoji
        button.setAttribute('aria-label', '发送表情：' + label)
        button.onclick = () => submit({ emoji })
        get('.room-emoji').append(button)
    }
    async function submit(payload) {
        if (sending || !state) return
        const room = state.room
        const key = JSON.stringify(payload)
        if (retry?.key !== key) retry = { key, id: newRoomTicket() }
        const text = field.value
        sending = true
        let ok
        try { ok = await send('chat', { ...payload, messageId: retry.id }) }
        finally { sending = false }
        if (state?.room !== room) return
        if (ok) {
            if (payload.text && field.value === text) field.value = ''
            note.textContent = ''
            retry = null
        } else note.textContent = '消息未确认送达，可以重试。'
    }
    form.onsubmit = event => {
        event.preventDefault()
        const text = field.value.trim()
        if (!text || [...text].length > 140) { note.textContent = '请输入 1 至 140 字。'; return }
        submit({ text })
    }
    rematch.onclick = () => { if (state) send('rematch', { round: state.round }) }
    return (data, busy) => {
        if (state?.room !== data?.room) {
            field.value = ''; retry = null; seen = 0; list.replaceChildren(); note.textContent = ''
        }
        state = data
        panel.hidden = !state
        if (!state) return
        get('.room-chat-seat').textContent = '第 ' + state.round + ' 局 · 你是 ' + state.side + ' 号玩家'
        const terminal = state.status === 'won' || state.status === 'draw'
        get('.room-again').hidden = !terminal
        const ready = state.ready || []
        const mine = ready.includes(state.side)
        if (terminal) {
            get('.room-ready').textContent = (ready.length ? ready.join('、') + ' 号已准备' : '等待玩家准备') +
                '（' + ready.length + '/' + state.players + '），全员准备后开局。' +
                (state.rankPending ? ' 上一局积分正在保存。' : '')
            rematch.textContent = mine ? '已准备' : '再来一局'
        }
        rematch.disabled = busy || mine
        for (const button of panel.querySelectorAll('form button,.room-emoji button')) button.disabled = busy
        for (const message of state.chat || []) {
            if (message.id <= seen) continue
            const item = document.createElement('li')
            const speaker = document.createElement('strong')
            const body = document.createElement('span')
            speaker.textContent = message.side + ' 号' + (message.side === state.side ? '（你）' : '') + ' · 第 ' + message.round + ' 局'
            body.textContent = message.emoji || message.text
            item.append(speaker, body)
            const atEnd = list.scrollHeight - list.scrollTop - list.clientHeight < 12
            list.append(item)
            if (atEnd) list.scrollTop = list.scrollHeight
            seen = message.id
        }
        while (list.children.length > (state.chat?.length || 0)) list.firstChild.remove()
    }
}

export function rankUpdateDue(prev, data) {
    if (!prev) return ['won','draw'].includes(data.status) && !data.rankPending
    if (prev.round && data.round > prev.round) return true
    return ['won','draw'].includes(data.status) && !data.rankPending &&
        (prev.status !== data.status || prev.rankPending)
}
