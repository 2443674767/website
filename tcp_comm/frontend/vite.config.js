import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const target = process.env.BACKEND_URL || 'http://127.0.0.1:18084'

function proxy(https, prefix) {
  const headers = { 'X-Forwarded-Proto': https ? 'https' : 'http' }
  const upstream = {
    target,
    headers,
    rewrite: (path) => path.slice(prefix.length),
    cookiePathRewrite: prefix ? { '/': prefix + '/' } : undefined,
  }
  return {
    '/api/blog/admin/': {
      target: process.env.BLOG_API_PROXY_TARGET || 'http://127.0.0.1:8081',
      headers,
    },
    [prefix + '/api/']: {
      ...upstream,
      configure(proxy) {
        proxy.on('proxyReq', (upstream, request) => {
          upstream.setHeader('X-Real-IP', request.socket.remoteAddress || '')
        })
      },
    },
    [prefix + '/media/']: upstream,
    [prefix + '/healthz']: upstream,
    [prefix + '/ws']: { ...upstream, ws: true },
  }
}

export default defineConfig(({ isPreview }) => {
  const { TLS_CERT, TLS_KEY } = process.env
  if (isPreview && Boolean(TLS_CERT) !== Boolean(TLS_KEY)) {
    throw new Error('HTTPS 预览需要同时设置 TLS_CERT 和 TLS_KEY')
  }
  const https =
    isPreview && TLS_CERT ? { cert: readFileSync(TLS_CERT), key: readFileSync(TLS_KEY) } : undefined
  const backendProxy = {
    name: 'chat-backend-proxy',
    config({ base = '/' }) {
      const prefix = base.replace(/\/$/, '')
      return {
        server: { proxy: proxy(false, prefix), strictPort: true },
        preview: { https, proxy: proxy(Boolean(https), prefix), strictPort: true },
      }
    },
  }
  return { plugins: [vue(), backendProxy] }
})
