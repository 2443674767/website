import assert from 'node:assert/strict'
import test from 'node:test'

import { planAppend, syncOwner } from './archive.mjs'
const at = '2026-12-01T12:34:56Z'
const turn = id => ({ id, at, question: '问\n' + id, answer: '答\n' + id, status: 'completed' })
const owner = { key: 'f'.repeat(64), label: '账号 · 示例', turns: [turn('12'), turn('14')] }

test('deduplicates settled turns and accepts a late older turn', () => {
  const log = planAppend([], owner)
  assert.deepEqual(log.filter(e => e.type === 'user/message').map(e => e.data.content[0].text), ['问\n12','问\n14'])
  assert.deepEqual(planAppend(log, owner), [])
  const extra = planAppend(log, { ...owner, turns: [turn('12'), turn('13'), turn('14')] })
  assert.deepEqual(extra.filter(e => e.type === 'assistant/message').map(e => e.data.message.id), ['site-assistant-13'])
  assert.equal(extra[0].seq, log.length)
})

test('recovers every partially persisted prefix of a turn without duplicates', () => {
  const log = planAppend([], owner)
  for (let end = 0; end <= log.length; end++) {
    assert.deepEqual(planAppend(log.slice(0, end), owner), log.slice(end))
  }
})

test('records the actual text and failure without fabricating a missing reply', () => {
  const log = planAppend([], { ...owner, turns: [{...turn('4'), status:'failed', answer:''}] })
  assert.equal(log.some(e => e.type === 'assistant/message'), false)
  assert.equal(log.at(-1).data.reason.kind, 'error')
  assert.equal(log[0].time, Date.parse(at))
})

test('writes a second round through the open DSH window and settles to one copy', async () => {
  const events = planAppend([], { ...owner, turns: owner.turns.slice(0, 1) })
  const live = {
    snapshotEvents: () => events,
    append(tuples) {
      for (const [type, data, opts] of tuples) {
        events.push({ type, data, ...opts, seq: events.length, time: Date.now() })
      }
    },
  }
  const id = 'site-' + owner.key
  let flushes = 0
  const ctx = {
    sessions: { get: key => key === id ? live : undefined },
    sessionPersistence: { flush: async () => { flushes++ } },
  }
  const workspace = { attachSession: async key => assert.equal(key, id) }
  await syncOwner(ctx, workspace, owner)
  await syncOwner(ctx, workspace, owner)
  assert.deepEqual(events.filter(e => e.type === 'user/message').map(e => e.data.id), ['site-user-12', 'site-user-14'])
  assert.equal(flushes, 2)
})
