import MapPrivateChat from './MapPrivateChat.js'
import {stickers} from './mapStickers.js'
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

const historyClock = new Intl.DateTimeFormat('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
const carStickerDuration = 4000
const lifetime = 24 * 60 * 60 * 1000
const assistantCommand = /^\/chat(?:\s+|$)/i

function messageNonce()
{
    const bytes = crypto.getRandomValues(new Uint8Array(16))
    return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}

function element(tag, className, text)
{
    const node = document.createElement(tag)
    if(className) node.className = className
    if(text) node.textContent = text
    return node
}

function stickerImage(sticker)
{
    const image = element('img')
    image.src = sticker.image
    image.alt = sticker.name
    image.draggable = false
    return image
}

function toolbarButton(className, label, key)
{
    const button = element('button', className, label)
    button.type = 'button'
    button.setAttribute('aria-keyshortcuts', key)
    const shortcut = element('kbd', '', key)
    shortcut.setAttribute('aria-hidden', 'true')
    button.append(shortcut)
    return button
}

// The timestamp and sequence in a Redis stream ID are numeric, including when
// two drivers send in the same millisecond.
function compareIDs(a, b)
{
    const [at, seq] = a.split('-').map(Number)
    const [otherAt, otherSeq] = b.split('-').map(Number)
    return at - otherAt || seq - otherSeq
}

function messageRow(message, formatter, sticker = stickers.find(item => item.key === message.sticker))
{
    const row = element('div', 'map-chat-line')
    row.dataset.messageId = message.id
    row.dataset.time = String(message.time)
    const time = element('time', '', formatter.format(message.time))
    time.dateTime = new Date(message.time).toISOString()
    const body = element('span', 'map-chat-message')
    if(message.sticker)
    {
        if(!sticker) return
        body.append(stickerImage(sticker))
    }
    else body.textContent = message.text
    row.append(time, element('b', '', message.name), body)
    return row
}

export default class MapChat
{
    constructor({ send, ask, loadPrivateHistory, releaseDriving, loadHistory, onSticker })
    {
        this.onSticker = onSticker
        this.send = send
        this.loadHistory = loadHistory
        this.clockOffset = 0
        this.channelGeneration = 0
        this.historyRequest = 0
        this.releaseDriving = releaseDriving
        this.compositionEnded = -Infinity
        this.root = element('section', 'map-chat')
        this.root.setAttribute('aria-label', '地图聊天')
        this.log = element('div', 'map-chat-log')
        this.log.setAttribute('role', 'log')
        this.log.setAttribute('aria-label', '地图消息')
        this.log.setAttribute('aria-live', 'polite')
        this.status = element('p', 'map-chat-status')
        this.status.setAttribute('role', 'status')
        this.toolbar = element('div', 'map-chat-toolbar')
        this.toolbar.setAttribute('role', 'group')
        this.toolbar.setAttribute('aria-label', '地图聊天操作')
        this.textButton = toolbarButton('map-chat-toggle-text', '发消息', 'Enter')
        this.wheelButton = toolbarButton('map-chat-toggle-wheel', '表情', 'Y')
        this.wheelButton.setAttribute('aria-haspopup', 'dialog')
        this.historyButton = element('button', 'map-chat-history-open', '聊天记录')
        this.historyButton.type = 'button'
        this.historyButton.setAttribute('aria-haspopup', 'dialog')
        this.privateChat = new MapPrivateChat({ read: loadPrivateHistory, ask })
        const privateButton = element('button', 'map-chat-private-open', '私聊')
        privateButton.type = 'button'
        privateButton.setAttribute('aria-haspopup', 'dialog')
        privateButton.addEventListener('click', () =>
        {
            this.releaseDriving()
            this.closeText()
            this.privateChat.open()
        })
        this.toolbar.append(this.textButton, this.wheelButton, this.historyButton, privateButton)
        this.makeHistory()
        this.makeComposer()
        this.makeWheel()
        this.root.append(this.log, this.status, this.audienceHint, this.form, this.toolbar, this.wheel, this.history, this.privateChat.dialog)
        document.querySelector('main').append(this.root)
        this.textButton.addEventListener('click', () => this.openText())
        this.wheelButton.addEventListener('click', () => this.openWheel())
        this.historyButton.addEventListener('click', () =>
        {
            this.releaseDriving()
            this.historyPages = []
            this.historyList.replaceChildren()
            this.history.showModal()
            this.showHistoryPage(0)
        })
        document.addEventListener('visibilitychange', () => { if(!document.hidden) this.expireRows() })
        document.addEventListener('pointerdown', event =>
        {
            if(!this.form.hidden && !this.root.contains(event.target)) this.closeText()
        })

        // Text input, IME, and wheel navigation must not reach the scene's
        // document/window driving, area, reset, sound, or Easter egg listeners.
        for(const kind of ['keydown', 'keyup', 'mousedown', 'wheel', 'touchstart'])
            this.root.addEventListener(kind, event => event.stopPropagation())
        window.addEventListener('keydown', event =>
        {
            if(event.repeat || event.isComposing || event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return
            if(event.key !== 'Enter' && event.key.toLowerCase() !== 'y') return
            if(document.querySelector('dialog[open]') || event.target.closest?.(
                'input, textarea, select, button, a[href], summary, [contenteditable]:not([contenteditable="false"]), .site-guide[open]'
            )) return
            event.preventDefault()
            event.stopImmediatePropagation()
            if(event.key === 'Enter') this.openText()
            else this.openWheel()
        }, true)
    }

    makeComposer()
    {
        this.form = element('form', 'map-chat-compose')
        this.form.hidden = true
        this.input = element('input')
        this.input.type = 'text'
        this.input.placeholder = '和车友聊天，或 /chat 公开提问'
        this.input.autocomplete = 'off'
        this.input.enterKeyHint = 'send'
        this.input.setAttribute('aria-label', '地图消息')
        this.audienceHint = element('p', 'map-chat-audience', '问题和小助理的回答对本频道所有人可见。')
        this.audienceHint.setAttribute('role', 'status')
        this.audienceHint.hidden = true
        this.input.addEventListener('input', () => this.updateAudienceHint())
        const send = element('button', 'map-chat-send', '发送')
        send.type = 'submit'
        const cancel = element('button', 'map-chat-cancel', '×')
        cancel.type = 'button'
        cancel.setAttribute('aria-label', '关闭输入框')
        cancel.addEventListener('click', () => this.closeText())
        this.form.append(this.input, send, cancel)
        this.input.addEventListener('compositionstart', () => { this.composing = true })
        this.input.addEventListener('compositionend', () =>
        {
            this.composing = false
            this.compositionEnded = performance.now()
        })
        this.input.addEventListener('keydown', event =>
        {
            if(this.composing || event.isComposing || event.keyCode === 229) return
            if(event.key === 'Escape')
            {
                event.preventDefault()
                this.closeText()
            }
        })
        this.form.addEventListener('submit', event =>
        {
            event.preventDefault()
            if(this.composing || performance.now() - this.compositionEnded < 45) return
            const text = this.input.value.trim()
            const command = assistantCommand.exec(text)
            const question = command && text.slice(command[0].length)
            if(command && !question)
            {
                this.status.textContent = '输入 /chat 加上问题，向源大侠的小助理公开提问。'
                return
            }
            if(Array.from(question || text).length > 160)
            {
                this.status.textContent = '每条消息最多 160 个字。'
                return
            }
            if(command) this.publish({ text: question }, true)
            else if(text) this.publish({ text })
            else this.closeText()
        })
    }

    updateAudienceHint()
    {
        this.audienceHint.hidden = this.form.hidden || !assistantCommand.test(this.input.value.trimStart())
    }

    openText()
    {
        this.releaseDriving()
        this.status.textContent = ''
        this.form.hidden = false
        this.toolbar.hidden = true
        this.input.focus({ preventScroll: true })
        this.updateAudienceHint()
    }

    closeText()
    {
        this.form.hidden = true
        this.audienceHint.hidden = true
        this.toolbar.hidden = false
        this.status.textContent = ''
        this.input.blur()
    }

    makeWheel()
    {
        this.wheel = element('dialog', 'map-chat-wheel')
        this.wheel.setAttribute('aria-label', '选择小车表情')
        this.options = stickers.map((sticker, index) =>
        {
            const option = element('button', 'map-chat-option')
            option.type = 'button'
            option.dataset.sticker = sticker.key
            option.setAttribute('aria-label', sticker.name)
            option.setAttribute('aria-keyshortcuts', String(index + 1))
            const angle = index * 2 * Math.PI / stickers.length
            option.style.left = (50 + 32 * Math.sin(angle)) + '%'
            option.style.top = (50 - 32 * Math.cos(angle)) + '%'
            option.append(stickerImage(sticker), element('span', '', sticker.name))
            option.addEventListener('click', () => this.publish({ sticker: sticker.key }))
            return option
        })
        const close = element('button', 'map-chat-wheel-close', '×')
        close.type = 'button'
        close.setAttribute('aria-label', '关闭表情轮盘')
        close.addEventListener('click', () => this.wheel.close())
        this.wheelStatus = element('p', 'map-chat-wheel-status')
        this.wheelStatus.setAttribute('role', 'status')
        this.wheel.append(...this.options, close, this.wheelStatus)
        this.wheel.addEventListener('click', event =>
        {
            if(event.target === this.wheel) this.wheel.close()
        })
        this.wheel.addEventListener('keydown', event =>
        {
            const index = Math.max(0, this.options.indexOf(document.activeElement))
            if(/^Arrow(Left|Right|Up|Down)$/.test(event.key))
            {
                event.preventDefault()
                const step = event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 1
                this.options[(index + step + stickers.length) % stickers.length].focus()
            }
            else if(!event.repeat && /^[1-5]$/.test(event.key))
            {
                event.preventDefault()
                this.options[Number(event.key) - 1].click()
            }
            else if(event.key.toLowerCase() === 'y' && !event.repeat)
            {
                event.preventDefault()
                this.wheel.close()
            }
        })
        this.wheel.addEventListener('close', () => this.wheelButton.blur())
    }

    openWheel()
    {
        if(this.wheel.open) return
        this.releaseDriving()
        this.closeText()
        this.wheelStatus.textContent = ''
        this.wheel.showModal()
        this.options[0].focus({ preventScroll: true })
    }

    resetChannel()
    {
        this.privateChat?.close()
        this.channelGeneration++
        this.historyRequest++
        this.sending = false
        this.retry = null
        this.input.value = ''
        this.closeText()
        if(this.history.open) this.history.close()
        if(this.wheel.open) this.wheel.close()
        this.log.replaceChildren()
        this.historyList.replaceChildren()
        this.status.textContent = ''
        this.historyPages = []
    }

    async publish(content, assistant = false)
    {
        if(this.sending) return
        const generation = this.channelGeneration
        this.sending = true
        const value = content.text ?? content.sticker
        const kind = content.text ? 'text' : 'sticker'
        const draft = this.input.value
        // Retry the same action with the same nonce if its reply was lost.
        if(!this.retry || this.retry.assistant !== assistant || this.retry.payload[kind] !== value)
        {
            this.retry = { assistant, payload: { ...content, nonce: messageNonce() } }
        }
        try
        {
            const message = await this.send(this.retry.payload, assistant)
            if(generation !== this.channelGeneration) return
            if(message) this.receive([message])
            this.retry = null
            if(kind === 'text' && this.input.value === draft)
            {
                this.input.value = ''
                this.closeText()
            }
            if(kind === 'sticker' && this.wheel.open) this.wheel.close()
        }
        catch(error)
        {
            if(generation !== this.channelGeneration) return
            const status = this.wheel.open ? this.wheelStatus : this.status
            status.textContent = error.message || '发送失败，请再试一次。'
        }
        finally { if(generation === this.channelGeneration) this.sending = false }
    }

    makeHistory()
    {
        this.history = element('dialog', 'map-chat-history')
        this.history.setAttribute('aria-label', '最近 24 小时的地图聊天记录')
        const heading = element('header')
        const close = element('button', 'map-chat-history-close', '关闭')
        close.type = 'button'
        close.addEventListener('click', () => this.history.close())
        heading.append(element('h2', '', '最近 24 小时'), close)
        this.historyList = element('div', 'map-chat-history-list')
        this.historyStatus = element('p', 'map-chat-history-status')
        this.historyStatus.setAttribute('role', 'status')
        const nav = element('footer')
        this.older = element('button', 'map-chat-history-older', '更早消息')
        this.newer = element('button', 'map-chat-history-newer', '较新消息')
        this.retryHistory = element('button', 'map-chat-history-retry', '重试')
        for(const button of [this.older, this.newer, this.retryHistory]) button.type = 'button'
        this.older.addEventListener('click', () => this.showHistoryPage(this.historyIndex + 1, this.oldestID))
        this.newer.addEventListener('click', () => this.showHistoryPage(this.historyIndex - 1, this.historyPages[this.historyIndex - 1]))
        nav.append(this.older, this.retryHistory, this.newer)
        this.history.append(heading, this.historyList, this.historyStatus, nav)
        this.history.addEventListener('close', () =>
        {
            ++this.historyRequest
            this.historyList.replaceChildren()
            this.historyButton.blur()
        })
    }

    async showHistoryPage(index, before)
    {
        const request = ++this.historyRequest
        this.older.disabled = this.newer.disabled = true
        this.retryHistory.hidden = true
        this.historyStatus.textContent = '正在读取…'
        try
        {
            const page = await this.loadHistory(before)
            if(request !== this.historyRequest) return
            this.setClock(page.serverTime)
            const cutoff = Date.now() + this.clockOffset - lifetime
            const rows = page.messages.filter(message => message.time > cutoff).map(message => messageRow(message, historyClock)).filter(Boolean)
            this.historyList.replaceChildren(...rows)
            this.historyIndex = index
            this.historyPages[index] = before
            this.oldestID = page.messages[0]?.id
            this.older.disabled = !page.hasMore || !this.oldestID
            this.newer.disabled = index === 0
            this.historyStatus.textContent = rows.length ? '' : '这一页没有最近 24 小时的消息。'
            this.historyList.scrollTop = this.historyList.scrollHeight
            this.expireRows()
        }
        catch(error)
        {
            if(request !== this.historyRequest) return
            this.historyStatus.textContent = error.message || '聊天记录读取失败。'
            this.retryHistory.hidden = false
            this.retryHistory.onclick = () => this.showHistoryPage(index, before)
        }
    }

    setClock(serverTime)
    {
        if(Number.isFinite(serverTime)) this.clockOffset = serverTime - Date.now()
    }

    expireRows()
    {
        window.clearTimeout(this.expiryTimer)
        const now = Date.now() + this.clockOffset
        let next = Infinity
        for(const list of [this.log, this.historyList])
        {
            let removed = false
            while(list.firstElementChild)
            {
                const expires = Number(list.firstElementChild.dataset.time) + lifetime
                if(expires > now)
                {
                    next = Math.min(next, expires)
                    break
                }
                list.firstElementChild.remove()
                removed = true
            }
            if(removed && list === this.historyList && this.history?.open)
            {
                this.older.disabled = true
                if(!list.childElementCount) this.historyStatus.textContent = '这一页的消息已满 24 小时。'
            }
        }
        if(Number.isFinite(next)) this.expiryTimer = window.setTimeout(() => this.expireRows(), Math.ceil(next - now))
    }

    receive(messages, serverTime)
    {
        this.setClock(serverTime)
        if(!messages?.length) return
        const now = Date.now() + this.clockOffset
        const cutoff = now - lifetime
        const atBottom = this.log.scrollHeight - this.log.clientHeight - this.log.scrollTop < 8
        for(const message of messages)
        {
            if(message.time <= cutoff) continue
            const rows = Array.from(this.log.children)
            if(rows.some(row => row.dataset.messageId === message.id)) continue
            const sticker = message.sticker && stickers.find(item => item.key === message.sticker)
            const row = messageRow(message, clock, sticker)
            if(!row) continue
            const later = rows.find(item => compareIDs(item.dataset.messageId, message.id) > 0)
            this.log.insertBefore(row, later || null)
            const remaining = carStickerDuration - Math.max(0, now - message.time)
            if(sticker && message.playerId && remaining > 0) this.onSticker?.(message, sticker.image, remaining)
        }
        while(this.log.childElementCount > 64) this.log.firstElementChild.remove()
        if(atBottom) this.log.scrollTop = this.log.scrollHeight
        this.expireRows()
    }
}
