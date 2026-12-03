<script setup>
import { ref, watch } from 'vue'
import AccountForm from './AccountForm.vue'

const props = defineProps({ login: Function, accountLogin: Function, initialNickname: String, feedback: Boolean, development: Boolean })
const emit = defineEmits(['feedback'])
const mode = ref(props.feedback ? 'login' : 'guest')
watch(() => props.feedback, (open) => switchMode(open ? 'login' : 'guest'))
const modes = [
  ['guest', '游客进入'],
  ['login', '账号登录'],
  ['register', '注册账号'],
]
const nickname = ref(props.initialNickname || '')
const busy = ref(false)
const error = ref('')
function switchMode(value) {
  mode.value = value
  error.value = ''
}
async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await props.login(nickname.value.trim())
  } catch (cause) {
    error.value = cause.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main id="login-screen" class="login-screen">
    <section class="login-card">
      <div class="brand-icon" aria-hidden="true">邻</div>
      <button v-if="!feedback" type="button" class="primary login-feedback-shortcut" :disabled="busy" @click="emit('feedback', true)">给站长留言</button>
      <span class="eyebrow">LAN CHAT / 在同一个网络里</span>
      <h1 v-if="development">进入开发对话</h1>
      <h1 v-else-if="feedback">给站长留言</h1>
      <h1 v-else>邻近一点，<br />聊得自在。</h1>
      <p v-if="development" class="intro">使用昵称或登录账号，继续讨论网站需求。</p>
      <p v-else-if="feedback" class="intro">游客可与小助理私聊，登录或注册账号后也可给站长留言。</p>
      <p v-else class="intro">一个属于大家的小聊天室。<br />和在线的伙伴打个招呼。</p>
      <div class="login-modes" role="group" aria-label="登录方式">
        <button
          v-for="[value, label] in modes"
          :key="value"
          type="button"
          :disabled="busy"
          :aria-pressed="mode === value"
          @click="switchMode(value)"
        >
          {{ label }}
        </button>
      </div>
      <form v-if="mode === 'guest'" id="login-form" @submit.prevent="submit">
        <label for="nickname">你的昵称</label
        ><input
          v-model="nickname"
          id="nickname"
          autocomplete="nickname"
          maxlength="24"
          placeholder="大家怎么称呼你？"
          required
        /><button class="primary" id="login-submit" :disabled="busy" type="submit">
          进入聊天室 <span aria-hidden="true">↗</span>
        </button>
        <p id="login-error" class="error" role="alert">{{ error }}</p>
      </form>
      <AccountForm
        v-else
        :key="mode"
        :mode="mode"
        :submit-account="props.accountLogin"
        @busy="busy = $event"
      />
      <button v-if="feedback" type="button" class="text-button feedback-login-entry" :disabled="busy" @click="emit('feedback', false)">
        返回聊天室登录
      </button>
      <div class="login-features" v-if="!feedback">
        <span>✦ 共享聊天记录</span><span>◉ 语音消息</span><span>♫ 群语音</span>
      </div>
      <p class="fineprint" v-if="!feedback">
        {{
          mode === 'guest' ? '昵称仅用于频道内显示 · 可查看频道历史消息' : '使用账号添加好友和收发私聊'
        }}
      </p>
    </section>
    <aside class="login-art" aria-hidden="true">
      <div class="orbit orbit-one"></div>
      <div class="orbit orbit-two"></div>
      <div class="art-bubble bubble-one">在吗？一起聊聊。<i>刚刚</i></div>
      <div class="art-bubble bubble-two">当然，随时在线。<span>✦</span></div>
      <div class="sound-card">
        <div class="sound-bars"><b></b><b></b><b></b><b></b><b></b><b></b><b></b><b></b><b></b></div>
        <small>让声音，拉近距离</small>
      </div>
      <div class="art-caption">SAME NETWORK.<br />MORE CONNECTION.</div>
    </aside>
  </main>
</template>
