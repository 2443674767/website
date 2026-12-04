import { readFileSync, readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import glsl from 'vite-plugin-glsl'

const projectRoot = fileURLToPath(new URL('.', import.meta.url))
const publicRoot = resolve(projectRoot, 'static')

function runtimeAssets()
{
    return {
        name: 'runtime-assets',
        apply: 'build',
        generateBundle()
        {
            const audioFiles = readdirSync(resolve(publicRoot, 'sounds'), { recursive: true })
                .filter(file => file.endsWith('.mp3')).map(file => 'sounds/' + file)
            const files = new Set([
                ...audioFiles, 'site-icon.svg', 'social/drive.png', 'work/2026work.html', 'draco/README.md',
                'draco/gltf/draco_decoder.wasm', 'draco/gltf/draco_wasm_wrapper.js', 'draco/gltf/draco_decoder.js'
            ])
            for(const fileName of files)
            {
                this.emitFile({ type: 'asset', fileName, source: readFileSync(resolve(publicRoot, fileName)) })
            }
            this.emitFile({ type: 'asset', fileName: 'license.txt', source: readFileSync(resolve(projectRoot, 'license.md')) })
        }
    }
}

function privateModels()
{
    return {
        name: 'private-models',
        configureServer(server)
        {
            // Vite serves its public directory separately from its filesystem allow/deny rules.
            server.middlewares.use((req, res, next) =>
            {
                let pathname
                try
                {
                    pathname = new URL(decodeURIComponent(req.url), 'http://localhost').pathname
                }
                catch
                {
                    res.writeHead(400).end()
                    return
                }
                if(/^\/models(?:\/|$)/i.test(pathname))
                {
                    res.writeHead(404).end()
                    return
                }
                next()
            })
        }
    }
}

export default ({ command }) => ({
    define: {
        __MODEL_RELEASE_VERSION__: JSON.stringify(process.env.MODEL_RELEASE_VERSION ||
            (command === 'build' ? readFileSync(resolve(projectRoot, '../../version'), 'utf8').trim() : ''))
    },
    root: 'src',
    publicDir: publicRoot,
    server: {
        host: true,
        fs: { deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/static/models/**', '**/model-files.json'] },
        proxy: {
            '/api/world/ws': { target: process.env.WORLD_API_PROXY_TARGET || 'http://127.0.0.1:8080', ws: true },
            '/chat/api/requirements': {
                target: process.env.MAP_VOICE_PROXY_TARGET || 'http://127.0.0.1:18084',
                rewrite: path => path.slice('/chat'.length)
            },
            '/chat/api/map/': {
                target: process.env.MAP_VOICE_PROXY_TARGET || 'http://127.0.0.1:18084',
                cookiePathRewrite: { '/': '/chat/' },
                ws: true, rewrite: path => path.slice('/chat'.length)
            },
            '/chat/api/online': { target: process.env.API_PROXY_TARGET || 'https://zhangyuan.click', changeOrigin: true },
            ...(process.env.CHAT_FRONTEND_PROXY_TARGET && {
                '/chat/': { target: process.env.CHAT_FRONTEND_PROXY_TARGET, ws: true }
            }),
            '/api/world/maps': { target: process.env.WORLD_API_PROXY_TARGET || 'http://127.0.0.1:8080', changeOrigin: false },
            '/api/world/map-visit': { target: process.env.WORLD_API_PROXY_TARGET || 'http://127.0.0.1:8080', changeOrigin: false },
            '/api/world/build-models': { target: process.env.WORLD_API_PROXY_TARGET || 'http://127.0.0.1:8080', changeOrigin: false },
            '/api/world': { target: process.env.WORLD_API_PROXY_TARGET || 'http://127.0.0.1:8080', changeOrigin: true },
            // Preserve the browser Host for the private AI controls' same-origin check.
            '/api/blog/admin/ai/': { target: process.env.BLOG_API_PROXY_TARGET || 'http://127.0.0.1:8081' },
            '/api/blog': { target: process.env.BLOG_API_PROXY_TARGET || 'http://127.0.0.1:8081', changeOrigin: true },
            '/api': { target: process.env.API_PROXY_TARGET || 'https://zhangyuan.click', changeOrigin: true },
            '/website/': { target: 'https://zhangyuan.click', changeOrigin: true }
        }
    },
    build: {
        outDir: '../dist', emptyOutDir: true, copyPublicDir: false,
        rollupOptions: { input: [resolve(projectRoot, 'src/index.html'), resolve(projectRoot, 'src/admin/index.html'), resolve(projectRoot, 'src/race/index.html'), resolve(projectRoot, 'src/games/index.html'), resolve(projectRoot, 'src/model-library/index.html')] }
    },
    plugins: [glsl(), runtimeAssets(), privateModels()]
})
