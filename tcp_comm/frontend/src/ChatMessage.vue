<script setup>
import { computed } from 'vue'
import Avatar from './Avatar.vue'
import { fileExpiration, fileStatus, formatFileSize } from './files'
import { chatPath } from './paths'

const props = defineProps({ mediaView: String, message: Object, own: Boolean, status: String })
defineEmits(['notice', 'photo', 'download'])

const formatter = new Intl.DateTimeFormat('zh-CN', {
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})
const mediaURL = computed(() => {
  const { media, channel_id } = props.message
  const path = chatPath('/media/' + encodeURIComponent(media))
  const query = new URLSearchParams({ view: props.mediaView || '' })
  if (channel_id && channel_id !== 'public') query.set('channel_id', channel_id)
  return path + '?' + query
})
const status = computed(() => props.status || fileStatus(props.message.file))
</script>

<template>
  <article class="message" :class="{ own }" :data-id="message.id">
    <Avatar :person="{ id: message.session_id, nickname: message.nickname }" />
    <div class="message-content">
      <div class="message-meta">
        <strong>{{ message.nickname }}{{ own ? ' · 我' : '' }}</strong>
        <time :datetime="message.created_at">{{ formatter.format(new Date(message.created_at)) }}</time>
      </div>
      <div class="message-bubble">
        <template v-if="message.kind === 'audio'">
          <div class="audio-caption">语音消息 · {{ Math.max(1, Math.round(message.duration)) }} 秒</div>
          <audio
            controls
            preload="none"
            :src="mediaURL"
            :aria-label="message.nickname + '的语音消息'"
            @error="$emit('notice', '录音无法播放，请检查网络或尝试更新浏览器')"
          />
        </template>
        <button
          v-else-if="message.kind === 'photo'"
          type="button"
          class="message-photo"
          :aria-label="'查看' + message.nickname + '的照片'"
          @click="$emit('photo', mediaURL)"
        >
          <img
            :alt="message.nickname + '的照片'"
            loading="lazy"
            :src="mediaURL"
            @error="$event.target.alt = '照片加载失败，点击重试或查看'"
          />
        </button>
        <div
          v-else-if="message.kind === 'file' && message.file"
          class="file-card"
          :data-file-id="message.file.id"
        >
          <strong class="file-name">{{ message.file.name }}</strong>
          <span class="file-meta">{{
            [formatFileSize(message.file.size), fileExpiration(message.file)].filter(Boolean).join(' · ')
          }}</span>
          <span class="file-card-status">{{ { expired: '已过期', deleted: '已删除' }[status] }}</span>
          <button
            type="button"
            class="secondary"
            :disabled="status !== 'ready'"
            @click="$emit('download', message.file)"
          >
            下载文件
          </button>
        </div>
        <div v-else class="message-text">{{ message.text }}</div>
      </div>
    </div>
  </article>
</template>
