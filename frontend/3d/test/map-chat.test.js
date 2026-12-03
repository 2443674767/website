import assert from 'node:assert/strict'
import test from 'node:test'
import MapChat from '../src/javascript/World/MapChat.js'

class TestElement extends EventTarget
{
    children = []
    dataset = {}
    textContent = ''
    focus() {}
    blur() {}
    setAttribute(name, value) { this[name] = value }
    append(...children) { this.children.push(...children) }
    replaceChildren(...children) { this.children = []; for(const item of children) this.insertBefore(item, null) }
    get firstElementChild() { return this.children[0] }
    remove() { this.parent.children.splice(this.parent.children.indexOf(this), 1) }
    get childElementCount() { return this.children.length }
    insertBefore(child, next)
    {
        child.parent = this
        this.children.splice(next ? this.children.indexOf(next) : this.children.length, 0, child)
    }
}

function installDocument(t)
{
    const previousWindow = globalThis.window
    globalThis.window = { setTimeout() {}, clearTimeout() {} }
    t.after(() => { globalThis.window = previousWindow })
    const previous = globalThis.document
    globalThis.document = { createElement: () => new TestElement() }
    t.after(() => { globalThis.document = previous })
}

test('poll and POST receipts share one chronological row per Redis stream ID', t =>
{
    installDocument(t)
    const chat = Object.create(MapChat.prototype)
    chat.log = new TestElement()
    chat.historyList = new TestElement()
    const first = { id: '2000-2', name: '游客42', text: '<img src=x>', time: 2000 }
    const second = { id: '2000-11', name: '游客31', sticker: 'bonk', time: 2000 }
    chat.receive([second], 2000)
    chat.receive([first, second])
    assert.deepEqual(chat.log.children.map(row => row.dataset.messageId), ['2000-2', '2000-11'])
    const [time, name, text] = chat.log.children[0].children
    assert.equal(time.dateTime, new Date(2000).toISOString())
    assert.equal(name.textContent, first.name)
    assert.equal(text.textContent, first.text)
    assert.equal(text.childElementCount, 0)
    assert.equal(chat.log.children[1].children[2].children[0].alt, '撞懵了')
})

test('live rows and the visible history page both expire while the map stays open', t =>
{
    installDocument(t)
    const chat = Object.create(MapChat.prototype)
    chat.log = new TestElement()
    chat.historyList = new TestElement()
    const now = Date.now()
    const day = 24 * 60 * 60 * 1000
    const messages = [now - day, now - day + 1000, now].map((time, i) => ({ id: time + '-0', time, name: '游客', text: String(i) }))
    chat.receive(messages, now)
    assert.equal(chat.log.childElementCount, 2)
    chat.historyList.replaceChildren(...Array.from(chat.log.children, row => {
        const copy = new TestElement()
        copy.dataset = { ...row.dataset }
        return copy
    }))
    chat.setClock(now + 1001)
    chat.expireRows()
    for(const list of [chat.log, chat.historyList]) assert.deepEqual(list.children.map(row => row.dataset.messageId), [messages[2].id])
})

test('the composer sends 160 Unicode characters, preserves overlong drafts and ignores IME confirmation', t =>
{
    installDocument(t)
    const sends = []
    const chat = Object.assign(Object.create(MapChat.prototype), { publish: payload => sends.push(payload), status: {} })
    chat.makeComposer()
    chat.input.value = '🚗'.repeat(161)
    chat.form.dispatchEvent(new Event('submit'))
    assert.equal(sends.length, 0)
    assert.equal(chat.input.value, '🚗'.repeat(161))
    assert.match(chat.status.textContent, /160/)
    chat.input.value = '🚗'.repeat(160)
    chat.input.dispatchEvent(new Event('compositionstart'))
    chat.form.dispatchEvent(new Event('submit'))
    chat.input.dispatchEvent(new Event('compositionend'))
    chat.form.dispatchEvent(new Event('submit'))
    assert.equal(sends.length, 0)
    chat.compositionEnded = -Infinity
    chat.form.dispatchEvent(new Event('submit'))
    assert.deepEqual(sends, [{ text: '🚗'.repeat(160) }])
})

test('ambiguous sends preserve the draft and reuse their nonce until acknowledged', async () =>
{
    const sent = []
    const chat = Object.assign(Object.create(MapChat.prototype), {
        input: { value: '到了' }, wheel: { open: false }, status: {},
        closeText() {},
        async send(payload)
        {
            sent.push(payload)
            if(sent.length === 1) throw new Error('重试')
        }
    })
    await chat.publish({ text: '到了' })
    assert.equal(chat.input.value, '到了')
    await chat.publish({ text: '到了' })
    assert.match(sent[0].nonce, /^[a-f0-9]{32}$/)
    assert.equal(sent[1].nonce, sent[0].nonce)
    assert.equal(chat.input.value, '')
})

test('history pages navigate by an exclusive cursor and an older response cannot replace a reopened dialog', async t =>
{
    installDocument(t)
    const calls = []
    const now = Date.now()
    const page = (id, hasMore) => ({
        serverTime: now, hasMore, messages: [{ time: now, id, name: '游客', sticker: 'heart' }]
    })
    const chat = Object.assign(Object.create(MapChat.prototype), {
        log: new TestElement(), historyList: new TestElement(), historyStatus: {},
        older: {}, newer: {}, retryHistory: {}, historyPages: [], historyRequest: 0,
        loadHistory(before) { return new Promise(resolve => calls.push({ before, resolve })) }
    })
    const latest = chat.showHistoryPage(0)
    calls[0].resolve(page('2000-0', true))
    await latest
    assert.equal(chat.newer.disabled, true)
    assert.equal(chat.older.disabled, false)
    const older = chat.showHistoryPage(1, chat.oldestID)
    assert.equal(calls[1].before, '2000-0')
    calls[1].resolve(page('1999-0', false))
    await older
    assert.equal(chat.older.disabled, true)
    assert.equal(chat.newer.disabled, false)
    const navigating = chat.showHistoryPage(0, chat.historyPages[0])
    const reopened = chat.showHistoryPage(0)
    calls[3].resolve(page('2002-0', true))
    await reopened
    calls[2].resolve(page('2001-0', true))
    await navigating
    assert.equal(chat.historyList.firstElementChild.dataset.messageId, '2002-0')
})

test('switching maps discards old history and an in-flight send receipt', async t =>
{
    installDocument(t)
    let acknowledge
    const chat = Object.assign(Object.create(MapChat.prototype), {
        channelGeneration: 0, historyRequest: 1, historyPages: ['old'], history: {}, wheel: {},
        input: { value: '旧频道' }, status: {}, log: new TestElement(), historyList: new TestElement(),
        closeText() {}, send() { return new Promise(resolve => { acknowledge = resolve }) }
    })
    chat.receive([{id:'12-0', time:Date.now(), text:'旧频道', name:'游客'}])
    const pending = chat.publish({text:'旧频道'})
    chat.resetChannel()
    chat.input.value = '新频道草稿'
    acknowledge({id:'13-0', time:Date.now(), text:'回执', name:'游客'})
    await pending
    assert.equal(chat.log.childElementCount, 0)
    assert.equal(chat.input.value, '新频道草稿')
    assert.equal(chat.retry, null)
    assert.equal(chat.historyRequest, 2)
    assert.deepEqual(chat.historyPages, [])
})

test('only fresh unique sticker receipts appear above the sender', t =>
{
    installDocument(t)
    const shown = []
    const chat = Object.assign(Object.create(MapChat.prototype), {
        log: new TestElement(), historyList: new TestElement(), onSticker: (...args) => shown.push(args)
    })
    const now = 10000
    const message = { id: '9100-0', time: 9100, playerId: 'a', name: '游客', sticker: 'heart' }
    chat.receive([{ ...message, id: '5000-0', time: 5000 }, message], now)
    chat.receive([message], now)
    assert.equal(shown.length, 1)
    const [sender, image, remaining] = shown[0]
    assert.equal(sender.playerId, 'a')
    assert.match(image, /heart\.webp$/)
    assert.ok(remaining > 3000 && remaining <= 3100)
    assert.equal(chat.log.childElementCount, 2)
})


function composer(t, options = {})
{
    installDocument(t)
    const chat = Object.assign(Object.create(MapChat.prototype), {
        channelGeneration: 0, clockOffset: 0, releaseDriving() {}, toolbar: {},
        log: new TestElement(), historyList: new TestElement(), wheel: {}, status: {}, ...options
    })
    chat.makeComposer()
    chat.input.value = ''
    return chat
}

test('the /chat composer explains the audience before sending and never restores private messages', async t =>
{
    let privateReads = 0
    const chat = composer(t, { loadPrivateHistory() { privateReads++; return { owner_key: 'owner', turns: [] } } })
    chat.openText()
    assert.match(chat.input.placeholder, /公开/)
    chat.input.value = '/CHAT  你好'
    chat.input.dispatchEvent(new Event('input'))
    assert.equal(chat.audienceHint.hidden, false)
    assert.match(chat.audienceHint.textContent, /问题.*回答.*本频道.*可见/)
    assert.equal(privateReads, 0)
    chat.input.value = '/chatroom 你好'
    chat.input.dispatchEvent(new Event('input'))
    assert.equal(chat.audienceHint.hidden, true)
    chat.input.value = '/chat'
    chat.form.dispatchEvent(new Event('submit'))
    assert.match(chat.status.textContent, /公开/)
})

test('a public assistant question retries with its nonce, receives one channel receipt, then shows the streamed reply once', async t =>
{
    const requests = []
    const time = Date.now()
    const question = { id: time + '-0', name: '游客', text: '/chat 你好', time }
    const reply = { id: time + '-1', name: '源大侠的小助理', playerId: 'map-assistant', text: '你好，车友！', time }
    const chat = composer(t, {
        async send(payload, assistant) {
            requests.push({ payload, assistant })
            if(requests.length === 1) throw new Error('回执丢失')
            chat.receive([question], time)
            return question
        }
    })
    chat.input.value = '/CHAT   你好'
    chat.form.dispatchEvent(new Event('submit'))
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(chat.input.value, '/CHAT   你好')
    chat.form.dispatchEvent(new Event('submit'))
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(requests.length, 2)
    assert.equal(requests[0].assistant, true)
    assert.match(requests[0].payload.nonce, /^[a-f0-9]{32}$/)
    assert.deepEqual(requests[0].payload, {text: '你好', nonce: requests[0].payload.nonce})
    assert.deepEqual(requests[1], requests[0])
    assert.equal(chat.input.value, '')
    chat.receive([question, reply], time)
    chat.receive([reply], time)
    assert.deepEqual(chat.log.children.map(row => row.children[2].textContent), ['/chat 你好', '你好，车友！'])
})

test('an ordinary message with the same body as a failed assistant command gets its own nonce', async t =>
{
    const requests = []
    const chat = composer(t, { async send(payload, assistant) {
        requests.push({ payload, assistant })
        if(requests.length === 1) throw new Error('重试')
    } })
    for(const text of ['/chat 你好', '你好', '/chatroom 你好'])
    {
        chat.input.value = text
        chat.form.dispatchEvent(new Event('submit'))
        await new Promise(resolve => setImmediate(resolve))
    }
    assert.deepEqual(requests.map(item => [item.payload.text, item.assistant]), [['你好', true], ['你好', false], ['/chatroom 你好', false]])
    assert.notEqual(requests[1].payload.nonce, requests[0].payload.nonce)
})
