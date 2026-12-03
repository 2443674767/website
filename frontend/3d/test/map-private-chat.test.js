import assert from 'node:assert/strict'
import test from 'node:test'
import MapPrivateChat from '../src/javascript/World/MapPrivateChat.js'

function setup(t, options = {})
{
    const makeElement = () => ({
        children: [], append(...children) { this.children.push(...children) },
        replaceChildren(...children) { this.children = children }
    })
    const document = globalThis.document
    globalThis.document = { createElement: makeElement }
    t.after(() => { globalThis.document = document })
    const view = Object.assign(Object.create(MapPrivateChat.prototype), {
        dialog: {open: true}, input: {value: ''}, status: {}, list: makeElement(), sendButton: {}, ...options
    })
    return view
}

const turn = { id: 15, user_text: '上次问题', assistant_text: '原来的回答', status: 'completed' }
const thread = { owner_key: 'browser-a', conversation_id: 12, scope: 'browser', turns: [turn] }
const text = el => (el.textContent || '') + (el.children || []).map(text).join('')

test('a guest starts with an empty view, sees this session’s replies, and retains its thread on identity refresh', async t => {
    let history = thread
    const sent = []
    const view = setup(t, { read: async () => history, ask: async payload => {
        sent.push(payload)
        if(sent.length === 1) throw new TypeError('连接中断')
        history = {...thread, turns: [...thread.turns, {id: 16, client_id: payload.client_id,
            user_text: '私下续问', assistant_text: '新回答', status: 'completed'}]}
        return {turn_id: 16, answer: '新回答', conversation_id: 12}
    } })
    await view.load()
    assert.equal(text(view.list), '')
    view.input.value = '私下续问'
    await view.submit()
    assert.equal(view.input.value, '私下续问')
    await view.submit()
    assert.equal(view.input.value, '')
    await view.load()
    assert.match(text(view.list), /私下续问.*新回答/)
    assert.doesNotMatch(text(view.list), /原来的回答/)
    assert.equal(view.thread.conversation_id, 12)
    assert.ok(sent[0].client_id)
    assert.deepEqual(sent, [0, 1].map(() => ({
        text: '私下续问', client_id: sent[0].client_id, owner_key: 'browser-a', conversation_id: 0
    })))
})

test('a session change clears private content immediately and ignores a delayed old read', async t => {
    let resolve
    const view = setup(t, {read: async () => thread})
    await view.load()
    view.input.value = '上个身份的草稿'
    view.read = () => new Promise(r => { resolve = r })
    const pending = view.load()
    let next
    view.read = () => new Promise(r => { next = r })
    const changed = view.sessionChanged()
    assert.equal(view.input.value, '')
    assert.equal(text(view.list), '')
    resolve(thread)
    await pending
    assert.equal(text(view.list), '')
    next({owner_key: 'browser-b', scope: 'browser', conversation_id: 0, turns: []})
    await changed
    assert.doesNotMatch(text(view.list), /原来的回答/)
})

test('an answer to a closed private chat cannot be shown under the next identity', async t => {
    let acknowledge
    const view = setup(t, {read: async () => thread, ask: () => new Promise(resolve => { acknowledge = resolve })})
    await view.load()
    view.input.value = '未完成的问题'
    const pending = view.submit()
    view.clear()
    view.read = async () => ({owner_key: 'second', conversation_id: 0, turns: []})
    await view.load()
    acknowledge({conversation_id: 12, turn_id: 16, answer: '旧回答'})
    await pending
    assert.equal(text(view.list), '')
    assert.equal(view.input.value, '')
})
