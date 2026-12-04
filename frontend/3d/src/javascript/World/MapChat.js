import MapPrivateChat from './MapPrivateChat.js'
import {stickers} from './mapStickers.js'
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

const carStickerDuration = 4000
const lifetime = 24 * 60 * 60 * 1000
const assistantCommand = /^\/chat(?:\s+|$)/i

const developmentCommand = /^\/chatdev(?:\s+|$)/i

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
    constructor({ send, ask, loadPrivateHistory, releaseDriving, onSticker })
    {
        this.onSticker = onSticker
        this.send = send
        this.ask = ask
        this.loadPrivateHistory = loadPrivateHistory
        this.clockOffset = 0
        this.channelGeneration = 0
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
        this.privateChat = new MapPrivateChat({ read: loadPrivateHistory, ask })
        const privateButton = this.privateButton = element('button', 'map-chat-private-open', '私聊')
        privateButton.type = 'button'
        privateButton.setAttribute('aria-haspopup', 'dialog')
        privateButton.addEventListener('click', () =>
        {
            this.releaseDriving()
            this.closeText()
            this.privateChat.open()
        })
        this.toolbar.append(this.textButton, this.wheelButton, privateButton)
        this.makeComposer()
        this.makeWheel()
        this.root.append(this.log, this.status, this.audienceHint, this.form, this.toolbar, this.wheel, this.privateChat.dialog)
        document.querySelector('main').append(this.root)
        this.textButton.addEventListener('click', () => this.openText())
        this.wheelButton.addEventListener('click', () => this.openWheel())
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

    setPersonalMap(personal)
    {
        this.privateButton.hidden = personal
        this.input.placeholder = personal ? '给当前地图的车友发消息' : '发消息、/chat 公开提问或 /chatdev 提需求'
    }

    makeComposer()
    {
        this.form = element('form', 'map-chat-compose')
        this.form.hidden = true
        this.input = element('input')
        this.input.type = 'text'
        this.input.placeholder = '发消息、/chat 公开提问或 /chatdev 提需求'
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
            const development = developmentCommand.exec(text)
            if(development)
            {
                const summary = text.slice(development[0].length)
                if(!summary || Array.from(summary).length > 160)
                    this.status.textContent = '用法：/chatdev 需求描述（1–160 个字，将公开展示在需求书架）'
                else this.publish({ requirement: summary })
                return
            }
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
        const draft = this.input.value.trimStart()
        const development = developmentCommand.test(draft)
        this.audienceHint.hidden = this.form.hidden || !(development || assistantCommand.test(draft))
        this.audienceHint.textContent = development ? '需求描述将公开展示在需求书架。' : '问题和小助理的回答对本频道所有人可见。'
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
        this.sending = false
        this.retry = null
        this.input.value = ''
        this.closeText()
        if(this.wheel.open) this.wheel.close()
        this.log.replaceChildren()
        this.status.textContent = ''
    }

    async publish(content, assistant = false)
    {
        if(this.sending) return
        const generation = this.channelGeneration
        this.sending = true
        const kind = content.requirement ? 'requirement' : content.text ? 'text' : 'sticker'
        const value = content[kind]
        const draft = this.input.value
        // Retry the same action with the same nonce if its reply was lost.
        if(!this.retry || this.retry.assistant !== assistant || this.retry.payload[kind] !== value)
        {
            this.retry = { assistant, payload: { ...content, nonce: messageNonce() } }
        }
        try
        {
            let receipt
            if(kind === 'requirement')
            {
                const retry = this.retry
                if(!retry.ownerKey)
                {
                    const history = await this.loadPrivateHistory()
                    if(generation !== this.channelGeneration) return
                    retry.ownerKey = history.owner_key
                }
                receipt = await this.ask({ intent: 'submit_requirement', text: value, client_id: retry.payload.nonce, owner_key: retry.ownerKey })
            }
            else
            {
                const message = await this.send(this.retry.payload, assistant)
                if(generation !== this.channelGeneration) return
                if(message) this.receive([message])
            }
            if(generation !== this.channelGeneration) return
            this.retry = null
            if(kind !== 'sticker' && this.input.value === draft)
            {
                this.input.value = ''
                this.closeText()
            }
            if(receipt) this.status.textContent = receipt.answer
            if(kind === 'sticker' && this.wheel.open) this.wheel.close()
        }
        catch(error)
        {
            if(generation !== this.channelGeneration) return
            if(error.code === 'session_changed') this.retry = null
            const status = this.wheel.open ? this.wheelStatus : this.status
            status.textContent = error.message || '发送失败，请再试一次。'
        }
        finally { if(generation === this.channelGeneration) this.sending = false }
    }

    setClock(serverTime)
    {
        if(Number.isFinite(serverTime)) this.clockOffset = serverTime - Date.now()
    }

    expireRows()
    {
        window.clearTimeout(this.expiryTimer)
        const now = Date.now() + this.clockOffset
        while(this.log.firstElementChild)
        {
            const expires = Number(this.log.firstElementChild.dataset.time) + lifetime
            if(expires > now)
            {
                this.expiryTimer = window.setTimeout(() => this.expireRows(), Math.ceil(expires - now))
                break
            }
            this.log.firstElementChild.remove()
        }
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
