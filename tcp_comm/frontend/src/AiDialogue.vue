<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { readAiTurn } from './aiStream'
import { withBrowserLock } from './developmentRoute'
import { runRequirementApproval } from './requirementAdmin.js'

const props = defineProps({ user: Object, request: Function, assistantName: String, mode: String, entry: {type:String, default:null} })
const emit = defineEmits(['session-changed'])
const flight = parent !== window && location.pathname === '/chat/flight/'
function openShelf() { parent.postMessage('flight-requirements', location.origin) }
const base = '/api/webmaster/ai/conversations'
const headers = { 'X-Expected-Session': props.user.id }
const lifetime = new AbortController()
const selected = ref(0), turns = ref([]), enabled = ref(null)
const loading = ref(false), sending = ref(false)
const development = props.mode === 'development'
const canWrite = computed(() => enabled.value === true || (development && enabled.value === false))
const adminReceipt = ref(''), statusError = ref(''), sendError = ref('')
const entryReady = ref(!props.entry)
const draft = ref(''), current = ref(null), viewport = ref(null)
const count = computed(() => Array.from(draft.value.trim()).length)
let submission, retry, timer
let visibleDescription = ''

function report(error, field) {
  if (error.code === 'session_changed' || error.status === 401) {
    emit('session-changed', { code: 'session_changed', message: '登录会话已变更，请刷新页面后继续。' })
    return
  }
  if (error.code === 'ai_disabled') enabled.value = false
  field.value = error.message || '连接失败，请重试。'
}

async function loadStatus() {
  if (loading.value || lifetime.signal.aborted) return
  loading.value = true
  const { signal } = lifetime
  try {
    const readStatus = () => props.request(base + (development ? '' : '?mode=general'), { headers, signal })
    const page = props.user.account_id ? await readStatus() : await withBrowserLock('assistant-memory', readStatus)
    if (signal.aborted) return
    enabled.value = page.enabled
    if (!entryReady.value) {
      const resolved = await props.request('/api/ai/requirements/' + props.entry + '/conversation', {
        method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' }, body: '{}', signal,
      })
      if (signal.aborted) return
      if (!Number.isSafeInteger(resolved.id) || resolved.id < 1) throw new Error('未能打开需求对话，请重试。')
      selected.value = resolved.id
      entryReady.value = true
    }
    statusError.value = ''
  } catch (error) {
    if (!signal.aborted) report(error, statusError)
  } finally {
    loading.value = false
  }
}

function bottom() {
  if (viewport.value) viewport.value.scrollTop = viewport.value.scrollHeight
}
function newConversation() {
  selected.value = 0
  turns.value = []
  visibleDescription = ''
  draft.value = sendError.value = adminReceipt.value = ''
  retry = null
}

function refresh() {
  if (!document.hidden) void loadStatus()
}
onMounted(() => {
  void loadStatus()
  window.addEventListener('focus', refresh)
  timer = setInterval(refresh, 20000)
})
onBeforeUnmount(() => {
  lifetime.abort()
  submission?.abort()
  clearInterval(timer)
  window.removeEventListener('focus', refresh)
})

async function send() {
  if (!entryReady.value || !canWrite.value || sending.value || count.value < 1 || count.value > 4000) return
  const input = draft.value.trim()
  let text = props.entry && input === '查询进度' ? '查询进度 #' + props.entry : input
  if (development && input === '提交需求' && visibleDescription) text = '提交需求 ' + visibleDescription
  const view = lifetime.signal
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
    }
    current.value = { client_id: retry.turn, user_text: input, assistant_text: '', status: 'pending', recording: development && enabled.value === false }
    await nextTick()
    bottom()
    let canSubmit = false
    const id = await props.request(base + '/' + selected.value + '/turns', options({ client_id: retry.turn, text }), response =>
      readAiTurn(response, chunk => {
        if (view.aborted || signal.aborted) return
        const el = viewport.value
        const follow = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 60
        current.value.assistant_text += chunk
        if (follow) nextTick(bottom)
      }, eligible => { canSubmit = eligible }))
    if (view.aborted) return
    turns.value.push({ ...current.value, id, status: 'completed' })
    if (canSubmit) visibleDescription = input
    draft.value = ''
    retry = null
  } catch (error) {
    if (view.aborted) return
    if (error.code === 'ai_processed') {
      draft.value = ''
      retry = null
      sendError.value = '上次发送的消息已处理。'
    } else {
      if (signal.aborted) sendError.value = '已停止接收回答。'
      else report(error, sendError)
      if (error.code === 'ai_failed') retry = null
    }
    if (current.value?.assistant_text) turns.value.push({ ...current.value, status: 'failed' })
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
      <p v-if="development" class="intro">在这里讨论网站改进。发送「/chatdev 需求描述」或「提交需求 公开摘要」，即可把这段文字放上需求书架并获得编号。只发送「提交需求」会公开当前窗口最近一条需求描述的原文。<button v-if="flight" type="button" class="text-button" @click="openShelf">查看需求书架</button><a v-else href="/#requirements" target="_blank" rel="noopener">查看需求书架</a></p>
      <p v-else class="intro">和小助理聊日常话题或问问地图玩法。</p>
      <details v-if="development" class="commands"><summary>查询进度与站长操作</summary>
        <p>发送「需求清单」查看最近公开的需求，{{ entry ? '「查询进度 #' + entry + '」查看本条需求的进度。单发「查询进度」也会查询这个编号。' : '「查询进度」查看自己的需求，或用「查询进度 #编号」查询指定需求。' }}<a href="/admin/" target="_blank" rel="noopener">站长登录</a>后可发送「开始开发 #编号」。</p>
      </details>
      <p class="scope">当前窗口只显示本次交流，历史记录仅站长可查看。</p>
      <p v-if="enabled === false" class="scope" role="status">{{ development ? '实时 AI 对话已关闭，仍可记录想法、提交需求和查询进度。' : '实时 AI 对话已关闭。' }}</p>
      <p v-if="statusError" class="error" role="alert">{{ statusError }} <button class="text-button" @click="loadStatus">重试</button></p>
      <p v-if="(enabled === null || !entryReady) && !statusError" class="social-empty" role="status">正在连接…</p>
      <template v-if="enabled !== null && entryReady">
        <button v-if="entry === null && selected && canWrite" class="text-button" type="button" :disabled="sending" @click="newConversation">新建对话</button>
        <div v-if="turns.length || current" ref="viewport" class="direct-history" aria-label="本次对话" tabindex="0">
          <div v-for="turn in current ? [...turns, current] : turns" :key="turn.client_id">
            <div class="direct-message own"><span class="direct-meta">你</span><p>{{ turn.user_text }}</p></div>
            <div class="direct-message"><span class="direct-meta">{{ assistantName }}</span><p v-if="turn.assistant_text">{{ turn.assistant_text }}</p>
              <small v-if="turn.status === 'failed'">这次回答未完成。</small>
              <small v-else-if="turn.status === 'pending'">{{ turn.recording ? '正在保存…' : turn === current && !turn.assistant_text ? '正在等待回答…' : '回答进行中…' }}</small>
            </div>
          </div>
        </div>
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
        <button v-else type="submit" class="primary" :aria-label="'发送给' + assistantName" :disabled="!count || count > 4000">{{ assistantName }}</button>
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
.direct-message p { font-size: 14px; line-height: 1.55; }
.actions { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
.ai-dialogue small { font-size: 12px; color: #5c7067; }
.actions small.error { color: #a23d37; }
</style>
