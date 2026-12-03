<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import AiDialogue from './AiDialogue.vue'

const props = defineProps({ user: Object, open: Boolean, entry: {type:String, default:null}, request: Function })
const emit = defineEmits(['close', 'login'])
const endpoint = '/api/webmaster/messages'
const sessionHeaders = { 'X-Expected-Session': props.user.id }
const sessionError = ref('')
function reloadSession() {
  location.reload()
}

function forgetRetry() {
  pending = null
  try { sessionStorage.removeItem(retryKey) } catch {}
}

function rejectStaleSession(error) {
  if (error.code !== 'session_changed') return false
  sessionError.value = error.message
  records.value.clear()
  draft.value = ''
  receipt.value = ''
  historyRequest++
  forgetRetry()
  return true
}
const assistantName = '源大侠的小助理'
const mode = ref('message')
const dialogueMode = ref('development')
const aiVisible = computed(() => mode.value === 'ai' && !sessionError.value)
const dialog = ref(null)
const draft = ref('')
const sending = ref(false)
const loading = ref(false)
const historyScope = ref('')
const records = ref(new Map())
const sorted = computed(() => [...records.value.values()].sort((a, b) => b.id - a.id))
const older = ref(false)
const receipt = ref('')
const historyError = ref('')
const sendError = ref('')
const count = computed(() => Array.from(draft.value.trim()).length)
const date = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
const retryKey = 'lan-chat-feedback-retry:' + props.user.id
let pending
let historyRequest = 0

async function load(before) {
  const request = ++historyRequest
  loading.value = true
  historyError.value = ''
  try {
    const page = await props.request(endpoint + (before ? '?before=' + before : ''), { headers: sessionHeaders })
    if (request !== historyRequest) return
    for (const message of page.messages) records.value.set(message.id, message)
    historyScope.value = page.history_scope
    older.value = page.messages.length === 50
  } catch (error) {
    if (!rejectStaleSession(error) && request === historyRequest) historyError.value = error.message
  } finally {
    if (request === historyRequest) loading.value = false
  }
}

const modeKey = 'lan-chat-feedback-mode:' + props.user.id
const dialogueModeKey = 'lan-chat-dialogue-mode:' + props.user.id
watch(dialogueMode, value => { if (props.entry !== null) return; try { sessionStorage.setItem(dialogueModeKey, value) } catch {} })
watch(mode, value => { if (props.entry !== null) return; try { sessionStorage.setItem(modeKey, value) } catch {} })

function openPanel() {
  try {
    mode.value = sessionStorage.getItem(modeKey) === 'ai' ? 'ai' : 'message'
    dialogueMode.value = sessionStorage.getItem(dialogueModeKey) === 'general' ? 'general' : 'development'
  } catch {}
  if (props.entry !== null || new URLSearchParams(location.search).get('assistant') === 'development') {
    mode.value = 'ai'
    dialogueMode.value = 'development'
    const url = new URL(location.href)
    url.searchParams.delete('assistant')
    history.replaceState(history.state, '', url)
  }
  dialog.value.showModal()
  if (props.entry === null && props.user.account_id && !sessionError.value) {
    records.value.clear()
    older.value = false
    void load()
  }
}
onMounted(() => { if (props.open) openPanel() })
watch(() => props.open, open => {
  if (open) openPanel()
  else dialog.value.close()
})

async function send() {
  if (sending.value || !count.value || count.value > 4000) return
  sending.value = true
  sendError.value = ''
  receipt.value = ''
  const text = draft.value.trim()
  try {
    // Keep only the digest and request ID in this tab if a response is lost.
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text))
    const hash = Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('')
    if (!pending) {
      try { pending = JSON.parse(sessionStorage.getItem(retryKey)) } catch {}
    }
    if (pending?.hash !== hash) pending = { hash, id: crypto.randomUUID() }
    try { sessionStorage.setItem(retryKey, JSON.stringify(pending)) } catch {}
    const message = await props.request(endpoint, {
      method: 'POST', headers: { ...sessionHeaders, 'Content-Type': 'application/json' },
      body: JSON.stringify({ client_id: pending.id, text }),
    })
    if (sessionError.value) return
    records.value.set(message.id, message)
    if (draft.value.trim() === text) draft.value = ''
    receipt.value = '已提交留言 #' + message.id
    forgetRetry()
  } catch (error) {
    if (rejectStaleSession(error)) return
    if (error.status === 409) forgetRetry()
    sendError.value = error.status ? error.message : '提交结果未确认，请检查网络后重试。'
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" class="friends-dialog feedback-dialog" :class="{ 'feedback-ai': aiVisible }" aria-labelledby="feedback-title" @close="emit('close')">
    <div class="social-heading">
      <h2 id="feedback-title">{{ entry !== null ? (entry ? '需求 #' + entry + ' · 继续沟通' : '新建开发对话') : aiVisible ? assistantName : '给站长留言' }}</h2>
      <button type="button" class="text-button" @click="dialog.close()">关闭</button>
    </div>
    <template v-if="sessionError">
      <p class="feedback-privacy" role="alert">{{ sessionError }}</p>
      <button type="button" class="primary" @click="reloadSession">刷新页面</button>
    </template>
    <template v-else>
      <div v-if="entry === null" class="login-modes feedback-modes" role="group" aria-label="留言方式">
        <button type="button" :aria-pressed="mode === 'message'" @click="mode = 'message'">普通留言</button>
        <button type="button" :aria-pressed="mode === 'ai'" @click="mode = 'ai'">{{ assistantName }}</button>
      </div>
      <template v-if="aiVisible && open">
        <div v-if="entry === null" class="login-modes dialogue-modes" role="group" aria-label="对话模式">
          <button type="button" :aria-pressed="dialogueMode === 'general'" @click="dialogueMode = 'general'">普通对话</button>
          <button type="button" :aria-pressed="dialogueMode === 'development'" @click="dialogueMode = 'development'">开发对话</button>
        </div>
        <AiDialogue :key="dialogueMode" :entry="entry" :mode="dialogueMode" :assistant-name="assistantName" :user="user" :request="request" @session-changed="rejectStaleSession" />
      </template>
      <template v-else-if="mode === 'message' && user.account_id">
        <p class="feedback-privacy">留言仅供你和站长查看。</p>
        <p v-if="historyScope === 'session'" class="feedback-scope">
          你的账号使用空密码。本次留言仅在当前登录会话可见，退出登录或更换设备后将无法查看。
        </p>
        <form v-if="historyScope" class="direct-compose" @submit.prevent="send">
          <label for="feedback-text">留言内容</label>
          <textarea id="feedback-text" v-model="draft" rows="3" placeholder="写下你想告诉站长的事…" required></textarea>
          <div class="feedback-actions">
            <small :class="{ error: count > 4000 }">{{ count }} / 4000 字</small>
            <button type="submit" class="primary" :disabled="sending || !count || count > 4000">
              {{ sending ? '正在提交…' : '提交留言' }}
            </button>
          </div>
        </form>
        <p v-if="sendError" class="error" role="alert">{{ sendError }}</p>
        <p v-if="receipt" class="social-feedback" role="status">{{ receipt }}</p>
        <section aria-labelledby="feedback-history-title">
          <h3 id="feedback-history-title">我的留言</h3>
          <ul v-if="sorted.length" class="feedback-history">
            <li v-for="message in sorted" :key="message.id">
              <div class="direct-meta"><strong>#{{ message.id }}</strong><time :datetime="message.created_at">{{ date.format(new Date(message.created_at)) }}</time></div>
              <p>{{ message.text }}</p>
            </li>
          </ul>
          <p v-else-if="!loading && !historyError" class="social-empty">还没有留言。</p>
          <p v-if="loading" class="social-empty" role="status">正在加载留言…</p>
          <p v-if="historyError" class="error" role="alert">{{ historyError }}</p>
          <button v-if="historyError || older" type="button" class="text-button" :disabled="loading" @click="load(sorted.at(-1)?.id)">
            {{ historyError ? '重新加载' : '查看更早的留言' }}
          </button>
        </section>
      </template>
      <template v-else-if="mode === 'message'">
        <p class="feedback-privacy">你正在使用昵称游客身份。可以与小助理私聊，或登录账号给站长留言。</p>
        <button type="button" class="primary" @click="emit('login')">切换到账号登录</button>
      </template>
    </template>
  </dialog>
</template>

<style scoped>
.feedback-dialog { display: none; }
.feedback-dialog[open] { display: block; overflow-y: auto; }
.feedback-dialog.feedback-ai[open] { display: flex; flex-direction: column; height: min(88dvh, 780px); max-height: calc(100dvh - 16px); overflow: hidden; }
.feedback-ai > .social-heading, .feedback-ai > .feedback-modes { flex: none; }
.feedback-modes { margin: 12px 0; }
.dialogue-modes { flex: none; margin: 0 0 10px; }
.dialogue-modes button { padding: 6px; }
.feedback-privacy, .feedback-scope { margin: 12px 0 18px; color: #466155; font-size: 14px; line-height: 1.65; }
.feedback-scope { padding: 8px 12px; background: #f2f5ef; border-radius: 8px; }
.feedback-actions { display: flex; justify-content: space-between; align-items: baseline; gap: 10px; }
.feedback-actions small { color: #5c7067; }
.feedback-actions .error { color: #a23d37; }
.feedback-dialog section { border-top: 1px solid var(--line); padding-top: 16px; margin-top: 16px; }
.feedback-dialog h3 { font-size: 15px; }
.feedback-history { list-style: none; margin: 8px 0; padding: 0; }
.feedback-history li { border-bottom: 1px solid var(--line); padding: 12px 0; }
.feedback-history p { white-space: pre-wrap; overflow-wrap: anywhere; line-height: 1.55; font-size: 14px; }
</style>
