// Native DSH v4 session records, following the official deepseek-chat-import event format.
import { readdir, readFile, stat } from 'node:fs/promises'
import { join } from 'node:path'

const ownerKey = /^[a-f0-9]{64}$/
const period = 3000

function message(role, id, text, source) {
  return { id, role, content: [{ type: 'text', text }], source }
}

function turnEvents(row, turn, withHead) {
  const step = 1
  const events = [
    { type: 'turn/start', data: { turn, siteTurnId: row.id, siteCreatedAt: row.at } },
    { type: 'step/start', data: { turn, step } },
  ]
  if (withHead) {
    events.push({
      type: 'system/message', surfaceOp: 'append',
      data: { turn, step, message: { id: 'site-system', role: 'system', content: [], source: { kind: 'system-prompt' } } },
    })
  }
  events.push({
    type: 'user/message', surfaceOp: 'append',
    data: message('user', 'site-user-' + row.id, row.question, { kind: 'user' }),
  })
  if (row.answer !== '' || row.status === 'completed') {
    const source = { kind: 'model', provider: 'personal-hub', model: '小站助理' }
    events.push({
      type: 'assistant/message', surfaceOp: 'append',
      data: { turn, step, message: message('assistant', 'site-assistant-' + row.id, row.answer, source), stream: [] },
    })
  }
  const reason = row.status === 'completed' ? { kind: 'completed' }
    : { kind: 'error', error: { code: 'SITE_REPLY_FAILED', message: '网站记录此轮回复失败' } }
  events.push({ type: 'step/end', data: { turn, step } }, { type: 'turn/end', data: { turn, reason } })
  return events
}

export function planAppend(stored, owner) {
  const done = new Set()
  let opened, lastTurn = 0, hasHead = false
  for (const event of stored) {
    if (event.type === 'turn/start') {
      lastTurn = Math.max(lastTurn, event.data.turn)
      opened = { seq: event.seq, turn: event.data.turn, id: event.data.siteTurnId, withHead: !hasHead }
    } else if (event.type === 'system/message') {
      hasHead = true
    } else if (event.type === 'turn/end' && opened?.turn === event.data.turn) {
      if (opened.id) done.add(opened.id)
      opened = undefined
    }
  }
  const additions = []
  let time = stored.at(-1)?.time ?? 0
  function add(event, at) {
    time = Math.max(time, Date.parse(at))
    additions.push({ ...event, seq: stored.length + additions.length, time })
  }
  if (!stored.length && owner.turns.length) {
    add({ type: 'session/title', data: { title: owner.label, messageSeqs: [], source: { kind: 'user' } } }, owner.turns[0].at)
  }
  if (opened) {
    // An administrator may be using the window. Only finish our own interrupted batch.
    const row = owner.turns.find(row => row.id === opened.id)
    if (!row) throw new Error('Session busy')
    const expected = turnEvents(row, opened.turn, opened.withHead)
    const tail = stored.slice(opened.seq)
    if (tail.some((event, i) => expected[i]?.type !== event.type)) throw new Error('Unexpected archive tail')
    for (const event of expected.slice(tail.length)) add(event, row.at)
    done.add(row.id)
    hasHead = true
  }
  for (const row of owner.turns) {
    if (done.has(row.id)) continue
    for (const event of turnEvents(row, ++lastTurn, !hasHead)) add(event, row.at)
    hasHead = true
    done.add(row.id)
  }
  return additions
}

export async function syncOwner(ctx, workspace, owner) {
  const id = 'site-' + owner.key
  const persistence = ctx.sessionPersistence
  const live = ctx.sessions.get(id)
  if (live) {
    // DSH owns the writer while a window is active. Appending via its Session
    // delivers the same events to subscribed clients and its persistence writer.
    const next = planAppend(live.snapshotEvents(), owner)
    if (next.length) live.append(next.map(({ type, data, surfaceOp }) =>
      surfaceOp ? [type, data, { surfaceOp }] : [type, data]))
    await persistence.flush()
  } else {
    const existing = await persistence.stat(id)
    const handle = existing ? await persistence.open(id, 'write') : await persistence.create({
      version: 4, id, createdAt: Date.parse(owner.turns[0].at), cwd: workspace.path, isSeeded: false,
    })
    try {
      const { events } = await handle.read()
      const next = planAppend(events, owner)
      if (next.length) await handle.append(next)
      await handle.flush()
      if (next.length) ctx.get('sessionProjectionCache')?.coldSnapshot(handle.header, 0, events.concat(next))
    } finally {
      await handle.close()
    }
  }
  await workspace.attachSession(id)
}

function checkSnapshot(owner, key) {
  if (owner?.key !== key || typeof owner.label !== 'string' || !Array.isArray(owner.turns)) throw new Error('Invalid snapshot')
  for (const row of owner.turns) {
    if (typeof row.id !== 'string' || !/^[1-9][0-9]*$/.test(row.id) || !Number.isFinite(Date.parse(row.at))
      || typeof row.question !== 'string' || typeof row.answer !== 'string' || !['completed','failed'].includes(row.status)) {
      throw new Error('Invalid turn')
    }
  }
}

export const name = 'personal-hub-chat-archive'
export const inject = ['sessions', 'sessionPersistence', 'workspaceRegistry']
export function apply(ctx) {
  const feed = process.env.PERSONAL_HUB_DSH_FEED
  const directory = process.env.PERSONAL_HUB_DSH_WORKSPACE
  if (!feed || !directory) throw new Error('Missing archive directory configuration')
  const synced = new Map()
  const warned = new Set()
  let stopped = false, timer, current
  function warn(key, error) {
    if (warned.has(key)) return
    warned.add(key)
    // Persistence errors may quote the transcript. Keep its content out of system logs.
    ctx.logger.warn('DSH archive retry for %s (%s)', key.slice(0, 12), error?.code || error?.name || 'error')
  }
  async function poll() {
    const workspace = await ctx.workspaceRegistry.create(directory, '小站助理聊天归档')
    for (const file of await readdir(feed)) {
      if (stopped) return
      if (!file.endsWith('.json') || !ownerKey.test(file.slice(0, -5))) continue
      const key = file.slice(0, -5)
      try {
        const path = join(feed, file)
        const info = await stat(path, { bigint: true })
        const version = [info.ino, info.size, info.ctimeNs].join(':')
        if (synced.get(key) === version) continue
        const owner = JSON.parse(await readFile(path, 'utf8'))
        checkSnapshot(owner, key)
        if (owner.turns.length) await syncOwner(ctx, workspace, owner)
        synced.set(key, version)
        warned.delete(key)
      } catch (error) {
        warn(key, error)
      }
    }
    warned.delete('feed')
  }
  function tick() {
    current = poll().catch(error => warn('feed', error)).finally(() => {
      if (!stopped) timer = setTimeout(tick, period)
    })
  }
  ctx.effect(() => {
    tick()
    return async () => { stopped = true; clearTimeout(timer); await current }
  }, 'personal-hub-chat-archive.poll')
}

export default { name, inject, apply }
