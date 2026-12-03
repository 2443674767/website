<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { readAiTurn } from './aiStream'
import { withBrowserLock } from './developmentRoute'
import { runRequirementApproval } from './requirementAdmin.js'

const props = defineProps({ user: Object, request: Function, assistantName: String, mode: String, entry: {type:String, default:null} })
const emit = defineEmits(['session-changed'])
const base = '/api/webmaster/ai/conversations'
const headers = { 'X-Expected-Session': props.user.id }
const lifetime = new AbortController()
const conversations = ref([]), selected = ref(0), turns = ref([])
const enabled = ref(null), scope = ref(''), more = ref(false)
const listing = ref(false), reading = ref(false), sending = ref(false)
const nextTurns = ref(0), nextConversations = ref(0)
const development = props.mode === 'development'
const canWrite = computed(() => enabled.value === true || (development && enabled.value === false))
const lastConversationKey = 'lan-chat-feedback-conversation:' + props.user.id + ':' + props.mode
const adminReceipt = ref('')
const linked = props.entry !== null
const entryReady = ref(!linked)
const olderError = ref('')
const listError = ref(''), detailError = ref(''), sendError = ref('')
const draft = ref(''), current = ref(null), viewport = ref(null)
const count = computed(() => Array.from(draft.value.trim()).length)
const lastPending = computed(() => turns.value.at(-1)?.status === 'pending')
let selection = new AbortController(), submission, retry, timer

function report(error, field) {
  if (error.code === 'session_changed' || error.status === 401) {
    emit('session-changed', { code: 'session_changed', message: '登录会话已变更，请刷新页面后继续。' })
    return
  }
  if (error.code === 'ai_disabled') enabled.value = false
  field.value = error.message || '连接失败，请重试。'
}

async function list({ before = 0, first = false } = {}) {
  if (listing.value) return
  listing.value = true
  try {
    const query = new URLSearchParams()
    if (!development) query.set('mode', 'general')
    if (before) query.set('before', before)
    const getPage = () => props.request(base + (query.size ? '?' + query : ''), { headers, signal: lifetime.signal })
    const page = first && !props.user.account_id ? await withBrowserLock('assistant-memory', getPage) : await getPage()
    if (lifetime.signal.aborted) return
    enabled.value = page.enabled
    scope.value = page.history_scope
    const unique = new Map(conversations.value.map(item => [item.id, item]))
    for (const item of page.conversations) unique.set(item.id, item)
    conversations.value = [...unique.values()].sort((a, b) => b.id - a.id)
    if (before || first) {
      more.value = page.conversations.length === 50
      nextConversations.value = page.conversations.at(-1)?.id || 0
    }
    listError.value = ''
    if (first && linked && !entryReady.value) {
      let id = 0
      if (props.entry) {
        const resolved = await props.request('/api/ai/requirements/' + props.entry + '/conversation', {
          method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' }, body: '{}', signal: lifetime.signal,
        })
        if (lifetime.signal.aborted) return
        if (!Number.isSafeInteger(resolved.id) || resolved.id < 1) throw new Error('未能打开需求对话，请重试。')
        id = resolved.id
      } else {
        const saved = history.state?.developmentConversation
        if (saved?.user === props.user.id && Number.isSafeInteger(saved.id) && saved.id > 0) id = saved.id
      }
      await choose(id)
      entryReady.value = true
    } else if (first && !linked && conversations.value.length) {
      let last = 0
      try { last = Number(sessionStorage.getItem(lastConversationKey)) } catch {}
      await choose(last || conversations.value[0].id)
    }
  } catch (error) {
    if (!lifetime.signal.aborted) report(error, listError)
  } finally {
    listing.value = false
  }
}

function bottom() {
  if (viewport.value) viewport.value.scrollTop = viewport.value.scrollHeight
}
async function read(before = 0) {
  const { signal } = selection
  if (!selected.value || reading.value) return
  reading.value = true
  try {
    const data = await props.request(base + '/' + selected.value + (before ? '?before=' + before : ''), { headers, signal })
    if (signal.aborted) return
    if (before) {
      const height = viewport.value?.scrollHeight || 0
      turns.value = [...data.turns, ...turns.value]
      nextTurns.value = data.next || 0
      olderError.value = ''
      await nextTick()
      if (!signal.aborted && viewport.value) viewport.value.scrollTop += viewport.value.scrollHeight - height
      return
    }
    if (data.conversation && !conversations.value.some(item => item.id === selected.value)) {
      conversations.value.push(data.conversation)
    }
    const overlap = turns.value.findIndex(turn => turn.id === data.turns[0]?.id)
    if (overlap > 0) turns.value = [...turns.value.slice(0, overlap), ...data.turns]
    else {
      turns.value = data.turns
      nextTurns.value = data.next || 0
    }
    detailError.value = ''
    // Resolve an ambiguous delivery from its durable client ID before allowing a retry.
    const saved = retry && data.turns.find(turn => turn.client_id === retry.turn)
    if (saved && saved.status !== 'pending') {
      if (saved.status === 'completed' && draft.value.trim() === retry.draft) draft.value = ''
      retry = null
    }
    await nextTick()
    bottom()
  } catch (error) {
    if (!signal.aborted) report(error, before ? olderError : detailError)
  } finally {
    if (!signal.aborted) reading.value = false
  }
}
function remember(id) {
  if (linked) {
    // A fresh link is blank. Reload/back retain the conversation created in this history entry.
    if (props.entry === '' && location.hash === '#development') {
      history.replaceState({ ...history.state, developmentConversation: {user:props.user.id,id} }, '')
    }
    return
  }
  try {
    if (id) sessionStorage.setItem(lastConversationKey, String(id))
    else sessionStorage.removeItem(lastConversationKey)
  } catch {}
}
async function choose(id) {
  selection.abort()
  submission?.abort()
  selection = new AbortController()
  selected.value = Number(id)
  remember(selected.value)
  nextTurns.value = 0
  olderError.value = ''
  turns.value = []
  current.value = null
  retry = null
  sending.value = false
  reading.value = false
  sendError.value = detailError.value = draft.value = adminReceipt.value = ''
  if (selected.value) await read()
}

function refresh() {
  if (document.hidden || lifetime.signal.aborted || (!entryReady.value && listError.value)) return
  void list({ first: enabled.value === null })
  if (lastPending.value && !sending.value) void read()
}
onMounted(() => {
  void list({ first: true })
  window.addEventListener('focus', refresh)
  timer = setInterval(refresh, 20000)
})
onBeforeUnmount(() => {
  lifetime.abort()
  selection.abort()
  submission?.abort()
  clearInterval(timer)
  window.removeEventListener('focus', refresh)
})

async function send() {
  if (!entryReady.value || !canWrite.value || sending.value || reading.value || detailError.value || lastPending.value || count.value < 1 || count.value > 4000) return
  const input = draft.value.trim()
  const text = props.entry && input === '查询进度' ? '查询进度 #' + props.entry : input
  const view = selection.signal
  submission = new AbortController()
  const signal = submission.signal
  if (retry?.draft !== input) retry = { draft: input, conversation: crypto.randomUUID(), turn: crypto.randomUUID() }
  const options = body => ({ method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' }, signal, body: JSON.stringify(body) })
  sending.value = true
  sendError.value = ''
  try {
    if (development) {
      let receipt
      try {
        receipt = await runRequirementApproval(text, signal)
      } catch (error) {
        if (!view.aborted) adminReceipt.value = error.message || '确认失败，请重试。'
        return
      }
      if (view.aborted) return
      if (receipt !== null) {
        adminReceipt.value = receipt
        draft.value = ''
        retry = null
        return
      }
    }
    if (!selected.value) {
      const title = Array.from(text).slice(0, 48).join('')
      const conversation = await props.request(base, options({ client_id: retry.conversation, title, mode: props.mode }))
      if (view.aborted) return
      selected.value = conversation.id
      remember(conversation.id)
      conversations.value = [conversation, ...conversations.value.filter(item => item.id !== conversation.id)]
    }
    current.value = { client_id: retry.turn, user_text: text, assistant_text: '', status: 'pending', recording: development && enabled.value === false }
    await nextTick()
    bottom()
    const id = await props.request(base + '/' + selected.value + '/turns', options({ client_id: retry.turn, text }), response =>
      readAiTurn(response, chunk => {
        if (view.aborted || signal.aborted) return
        const el = viewport.value
        const follow = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 60
        current.value.assistant_text += chunk
        if (follow) nextTick(bottom)
      }))
    if (view.aborted) return
    turns.value = [...turns.value, { ...current.value, id, status: 'completed' }]
    draft.value = ''
    retry = null
  } catch (error) {
    if (view.aborted) return
    if (signal.aborted) sendError.value = '已停止接收回答。'
    else report(error, sendError)
    current.value = null
    if (selected.value && !lifetime.signal.aborted) await read()
  } finally {
    if (!view.aborted) {
      sending.value = false
      current.value = null
    }
  }
}
</script>

<template>
  <div class="ai-dialogue">
    <div class="dialogue-scroll">
      <p v-if="development" class="intro">在这里讨论网站改进。发送「提交需求 公开摘要」即可把摘要放上需求书架。只发送「提交需求」会公开本对话最近一条需求描述的原文。<a href="/#requirements" target="_blank" rel="noopener">查看需求书架</a></p>
      <p v-else class="intro">和小助理聊日常话题或问问地图玩法。普通对话记录仅供你和站长查看。</p>
      <details v-if="development" class="commands"><summary>查询进度与站长操作</summary>
        <p>发送「需求清单」查看最近公开的需求，{{ entry ? '「查询进度 #' + entry + '」查看本条需求的进度。单发「查询进度」也会查询这个编号。' : '「查询进度」查看自己的需求，或用「查询进度 #编号」查询指定需求。' }}<a href="/admin/" target="_blank" rel="noopener">站长登录</a>后可发送「开始开发 #编号」。</p>
      </details>
      <p v-if="scope === 'browser'" class="scope">游客私聊保存在本站，可用同一浏览器继续；清除站点数据后无法找回。</p>
      <p v-if="scope === 'session'" class="scope">你的账号使用空密码，对话记录仅在当前登录会话可见。</p>
      <p v-if="enabled === false" class="scope" role="status">{{ development ? '实时 AI 对话已关闭，仍可记录想法、提交需求和查询进度。' : '实时 AI 对话已关闭。你可以查看历史对话，或给站长发普通留言。' }}</p>
      <p v-if="listError" class="error" role="alert">{{ listError }} <button class="text-button" @click="list({ first: enabled === null || !entryReady })">重新加载对话</button></p>
      <p v-if="(enabled === null || !entryReady) && !listError" class="social-empty" role="status">正在加载对话…</p>
      <template v-if="enabled !== null && entryReady">
        <div v-if="!linked && conversations.length" class="dialogue-picker">
          <label for="ai-conversations">我的对话历史</label>
          <select id="ai-conversations" :value="selected" @change="choose($event.target.value)">
            <option v-if="!selected" :value="0">新对话</option>
            <option v-for="item in conversations" :key="item.id" :value="item.id">{{ item.title }}</option>
          </select>
          <button v-if="canWrite && selected" type="button" class="secondary" @click="choose(0)">新建对话</button>
        </div>
        <button v-if="!linked && more" type="button" class="text-button" :disabled="listing" @click="list({ before: nextConversations })">加载更早的对话</button>
        <p v-if="reading" class="social-empty" role="status">正在读取历史…</p>
        <p v-if="detailError" class="error" role="alert">{{ detailError }} <button class="text-button" @click="read()">刷新对话</button></p>
        <div v-if="turns.length || current" ref="viewport" class="direct-history" aria-label="对话记录" tabindex="0">
          <button v-if="nextTurns" type="button" class="text-button" :disabled="reading || sending" @click="read(nextTurns)">查看更早的记录</button>
          <p v-if="olderError" class="error" role="status">{{ olderError }}</p>
          <div v-for="turn in current ? [...turns, current] : turns" :key="turn.client_id">
            <div class="direct-message own"><span class="direct-meta">你</span><p>{{ turn.user_text }}</p></div>
            <div class="direct-message"><span class="direct-meta">{{ assistantName }}</span><p v-if="turn.assistant_text">{{ turn.assistant_text }}</p>
              <small v-if="turn.status === 'failed'">这次回答未完成。</small>
              <small v-else-if="turn.status === 'pending'">{{ turn.recording ? '正在保存…' : turn === current && !turn.assistant_text ? '正在等待回答…' : '回答进行中…' }}</small>
            </div>
          </div>
        </div>
        <p v-else-if="enabled === false && !reading && !detailError" class="social-empty">还没有对话记录。</p>
        <button v-if="lastPending && !sending" type="button" class="text-button" :disabled="reading" @click="read()">刷新对话</button>
        <p v-if="adminReceipt" class="scope" role="status"><strong>站长操作</strong> {{ adminReceipt }}</p>
        <p v-if="sendError" class="error" role="status">{{ sendError }}</p>
      </template>
    </div>
    <form v-if="entryReady && (canWrite || sending)" class="direct-compose" @submit.prevent="send">
      <label for="ai-prompt">{{ development ? '需求内容' : '聊天内容' }}</label>
      <textarea id="ai-prompt" v-model="draft" :disabled="sending" rows="2" :placeholder="turns.length ? '继续这段对话…' : development ? '描述你的改进想法…' : '和小助理聊聊…'"></textarea>
      <div class="actions">
        <small :class="{ error: count > 4000 }">{{ count }} / 4000 字</small>
        <button v-if="sending" type="button" class="secondary" @click="submission?.abort()">停止回答</button>
        <button v-else type="submit" class="primary" :aria-label="'发送给' + assistantName" :disabled="reading || !!detailError || lastPending || !count || count > 4000">{{ assistantName }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.ai-dialogue { display: flex; flex-direction: column; flex: 1; min-height: 0; gap: 10px; }
.dialogue-scroll { display: flex; flex-direction: column; gap: 8px; min-height: 0; overflow-y: auto; flex: 1; }
.dialogue-scroll > * { flex-shrink: 0; }
.dialogue-scroll .direct-history { flex: 1 0 90px; height: auto; overflow-anchor: none; }
.ai-dialogue .intro, .ai-dialogue .scope { margin: 0; }
.ai-dialogue .direct-compose { flex: none; border-top: 1px solid var(--line); padding-top: 8px; }
.ai-dialogue textarea { resize: none; }
.ai-dialogue .actions .primary { margin-top: 0; }
.ai-dialogue .actions { margin-top: 6px; }
.intro, .scope { font-size: 14px; color: #466155; line-height: 1.65; }
.scope { padding: 8px 12px; border-radius: 8px; background: #f2f5ef; }
.commands { color: #466155; font-size: 13px; }
.commands summary { cursor: pointer; }
.commands p { margin: 6px 0; }
.dialogue-picker { display: flex; align-items: center; gap: 8px; }
.dialogue-picker label { flex: none; font-size: 13px; font-weight: 600; }
.dialogue-picker select { min-width: 0; flex: 1; padding: 8px; font: inherit; color: inherit; border: 1px solid #cddbd3; border-radius: 8px; background: white; }
.dialogue-picker button, .actions button { flex: none; }
.direct-message p { font-size: 14px; line-height: 1.55; }
.actions { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
.ai-dialogue small { font-size: 12px; color: #5c7067; }
.actions small.error { color: #a23d37; }
</style>
