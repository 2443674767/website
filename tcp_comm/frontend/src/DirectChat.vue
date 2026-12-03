<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps({ user: Object, person: Object, messages: Map, request: Function })
const emit = defineEmits(['recheck', 'received'])
const path = '/api/friends/' + encodeURIComponent(props.person.id) + '/messages'
const headers = { 'If-Match': String(props.person.generation) }
const sorted = computed(() => Array.from(props.messages?.values() || []).sort((a, b) => a.id - b.id))
const viewport = ref(null)
const sending = ref(false)
const deliveryError = ref('')
const draft = ref('')
let active = true
let retry = null
const date = new Intl.DateTimeFormat('zh-CN', {
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})

function bottom() {
  if (viewport.value) viewport.value.scrollTop = viewport.value.scrollHeight
}
function nearBottom() {
  const el = viewport.value
  return !el || el.scrollHeight - el.scrollTop - el.clientHeight < 70
}
function report(error) {
  if (!active) return
  deliveryError.value = error.message
  if ([403, 404, 409, 412].includes(error.status)) emit('recheck')
}
async function send() {
  const text = draft.value.trim()
  if (!text || sending.value) return
  const clientID = retry?.text === text ? retry.clientID : crypto.randomUUID()
  retry = { text, clientID }
  sending.value = true
  deliveryError.value = ''
  try {
    const message = await props.request(path, {
      method: 'POST',
      headers: { ...headers, 'Content-Type': 'application/json' },
      body: JSON.stringify({ client_id: clientID, text }),
    })
    if (!active) return
    emit('received', message)
    if (draft.value.trim() === text) draft.value = ''
    retry = null
    nextTick(bottom)
  } catch (error) {
    report(error)
  } finally {
    if (active) sending.value = false
  }
}
function shortcut(event) {
  if (
    event.key === 'Enter' &&
    !event.shiftKey &&
    !event.isComposing &&
    matchMedia('(min-width:641px)').matches
  ) {
    event.preventDefault()
    send()
  }
}
watch(() => sorted.value.length, () => { if (nearBottom()) nextTick(bottom) })
onBeforeUnmount(() => {
  active = false
})
</script>
<template>
  <div class="direct-conversation">
    <div ref="viewport" class="direct-history" role="log" aria-label="私聊记录">
      <p v-if="!sorted.length" class="social-empty">这里显示连接后收到的新私聊。</p>
      <article
        v-for="message in sorted"
        :key="message.id"
        class="direct-message"
        :class="{ own: message.sender_id === user.account_id }"
      >
        <div class="direct-meta">
          <span>{{ message.sender_id === user.account_id ? '我' : person.username }}</span>
          <time :datetime="message.created_at">{{ date.format(new Date(message.created_at)) }}</time>
        </div>
        <p>{{ message.text }}</p>
      </article>
    </div>
    <form class="direct-compose" @submit.prevent="send">
      <label for="private-draft">私聊内容</label>
      <textarea
        id="private-draft"
        v-model="draft"
        rows="2"
        maxlength="4000"
        placeholder="写下私聊消息"
        @keydown="shortcut"
      ></textarea>
      <p v-if="deliveryError" class="error" role="alert">{{ deliveryError }}</p>
      <button type="submit" class="primary" :disabled="sending || !draft.trim()">发送私聊</button>
    </form>
  </div>
</template>
