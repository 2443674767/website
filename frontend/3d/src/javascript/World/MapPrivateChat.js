// This dialog owns its transcript and draft. Neither passes through the public map feed.
export default class MapPrivateChat
{
    constructor({ read, ask })
    {
        this.read = read
        this.ask = ask
        this.dialog = document.createElement('dialog')
        this.dialog.className = 'map-chat-history map-private-dialog'
        this.dialog.setAttribute('aria-labelledby', 'map-private-title')
        this.dialog.innerHTML = `
            <header><h2 id="map-private-title">与源大侠的小助理私聊</h2><button type="button" data-close>关闭</button></header>
            <p>这是普通对话，记录仅供你和站长查看。<a href="/chat/#development" target="_blank" rel="noopener">进入开发对话</a></p>
            <div class="map-private-log" role="log" aria-label="私聊记录"></div>
            <p class="map-private-status" role="status"></p>
            <form>
                <label for="map-private-question">私聊问题</label>
                <input id="map-private-question" autocomplete="off" enterkeyhint="send" required>
                <footer><button type="button" data-refresh>刷新记录</button><button type="submit">发送私聊</button></footer>
            </form>`
        this.list = this.dialog.querySelector('.map-private-log')
        this.status = this.dialog.querySelector('.map-private-status')
        this.input = this.dialog.querySelector('input')
        this.sendButton = this.dialog.querySelector('button[type=submit]')
        this.dialog.querySelector('[data-close]').addEventListener('click', () => this.close())
        this.dialog.querySelector('[data-refresh]').addEventListener('click', () => this.load())
        this.dialog.querySelector('form').addEventListener('submit', event =>
        {
            event.preventDefault()
            if(!this.composing && performance.now() - (this.compositionEnded ?? -Infinity) > 45)
                this.submit()
        })
        this.input.addEventListener('compositionstart', () => { this.composing = true })
        this.input.addEventListener('compositionend', () =>
        {
            this.composing = false
            this.compositionEnded = performance.now()
        })
        this.dialog.addEventListener('close', () => { if(!this.dialog.open) this.clear() })
        document.addEventListener('visibilitychange', () =>
        {
            if(!document.hidden && this.dialog.open) this.load()
        })
        window.addEventListener('pagehide', () => this.close())
        if(typeof window.BroadcastChannel === 'function')
        {
            this.sessionChanges = new BroadcastChannel('/chat/session-changed')
            this.sessionChanges.onmessage = () => this.sessionChanged()
        }
    }

    open()
    {
        if(this.dialog.open) return
        this.dialog.showModal()
        this.load()
    }

    close()
    {
        if(this.dialog.open) this.dialog.close()
        this.clear()
    }

    clear()
    {
        this.reading?.abort()
        this.reading = null
        // Let an accepted turn finish on the server if the driver closes the dialog.
        this.writing = null
        this.thread = null
        this.ownerKey = null
        this.retry = null
        this.input.value = ''
        this.composing = false
        this.list.replaceChildren()
        this.status.textContent = ''
    }

    sessionChanged()
    {
        this.clear()
        if(this.dialog.open) return this.load()
    }

    render(turns)
    {
        const rows = []
        for(const turn of turns)
        {
            const reply = turn.status === 'completed' ? turn.assistant_text :
                turn.status === 'pending' ? '正在回答…' : (turn.assistant_text || '这次回复中断，请重新提问。')
            for(const [name, text] of [['你', turn.user_text], ['源大侠的小助理', reply]])
            {
                const row = document.createElement('p')
                const sender = document.createElement('b')
                sender.textContent = name
                const message = document.createElement('span')
                message.textContent = text
                row.append(sender, message)
                rows.push(row)
            }
        }
        this.list.replaceChildren(...rows)
        this.list.scrollTop = this.list.scrollHeight
        this.status.textContent = rows.length ? '' : '还没有私聊记录。'
    }

    async load()
    {
        if(!this.dialog.open) return
        this.reading?.abort()
        const request = this.reading = new AbortController()
        this.thread = null
        this.sendButton.disabled = true
        this.list.replaceChildren()
        this.status.textContent = '正在读取私聊记录…'
        try
        {
            const page = await this.read(request.signal)
            if(this.reading !== request || !this.dialog.open) return
            if(this.ownerKey && this.ownerKey !== page.owner_key)
            {
                this.writing = null
                this.retry = null
                this.input.value = ''
            }
            this.ownerKey = page.owner_key
            this.thread = page
            const saved = this.retry && page.turns.find(turn => turn.client_id === this.retry.client_id)
            if(saved && saved.status !== 'pending')
            {
                if(saved.status === 'completed' && this.input.value.trim() === this.retry.text) this.input.value = ''
                this.retry = null
            }
            this.render(page.turns)
        }
        catch(error)
        {
            if(this.reading === request) this.status.textContent = error.message || '读取失败，请刷新记录。'
        }
        finally
        {
            if(this.reading === request)
            {
                this.reading = null
                this.sendButton.disabled = !this.thread || Boolean(this.writing)
            }
        }
    }

    async submit()
    {
        if(!this.dialog.open || !this.thread || this.reading || this.writing) return
        const text = this.input.value.trim()
        if(!text || Array.from(text).length > 160)
        {
            this.status.textContent = '请输入 1–160 个字的问题。'
            return
        }
        if(this.retry?.text !== text)
        {
            const bytes = crypto.getRandomValues(new Uint8Array(16))
            this.retry = {
                text, client_id: Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join(''),
                owner_key: this.thread.owner_key, conversation_id: this.thread.conversation_id
            }
        }
        const payload = this.writing = this.retry
        this.sendButton.disabled = true
        this.status.textContent = '小助理正在回答…'
        try
        {
            const reply = await this.ask(payload)
            if(this.writing !== payload || !this.dialog.open) return
            this.retry = null
            if(this.input.value.trim() === text) this.input.value = ''
            if(!this.thread || (this.thread.conversation_id && this.thread.conversation_id !== reply.conversation_id))
            {
                await this.load()
                return
            }
            this.thread.conversation_id = reply.conversation_id
            const turns = this.thread.turns.filter(turn => turn.id !== reply.turn_id)
            turns.push({id: reply.turn_id, user_text: text, assistant_text: reply.answer, status: 'completed'})
            this.thread.turns = turns.slice(-20)
            this.render(this.thread.turns)
        }
        catch(error)
        {
            if(this.writing !== payload || !this.dialog.open) return
            if(error.code === 'session_changed') { await this.sessionChanged(); return }
            if(error.code === 'ai_failed') this.retry = null
            this.status.textContent = error.message || '提问失败，请重试。'
        }
        finally
        {
            if(this.writing === payload)
            {
                this.writing = null
                this.sendButton.disabled = !this.thread || Boolean(this.reading)
            }
        }
    }
}
