import { createApp } from 'vue'
import './style.css'
import './files.css'
import './photos.css'
import { chatPage } from './paths'

if (parent !== window && chatPage(location.pathname) === '/flight/') {
  window.addEventListener('keydown', event => {
    if (event.key === 'Escape' && !event.defaultPrevented && !document.querySelector('dialog[open], [aria-modal="true"]'))
      parent.postMessage('return-to-world', location.origin)
  })
}

if (/^\/files\/[^/]+\/?$/.test(chatPage(location.pathname))) {
  document.title = '文件分享 · 邻语'
  document.body.classList.add('file-share')
  import('./PrivateShare.vue').then(({ default: page }) => createApp(page).mount('#root'))
} else {
  import('./Chat.vue').then(({ default: page }) => createApp(page).mount('#root'))
}
