import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const server = fileURLToPath(new URL('../../../server/', import.meta.url))
const out = fileURLToPath(new URL('../src/games/generated-puzzles/', import.meta.url))
mkdirSync(out, { recursive: true })
const goroot = execFileSync('go', ['env', 'GOROOT'], { cwd: server, encoding: 'utf8' }).trim()
copyFileSync(join(goroot, 'lib/wasm/wasm_exec.js'), join(out, 'runtime.js'))
execFileSync('go', ['build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w', '-o', join(out, 'games.wasm'), './cmd/puzzlewasm'], {
    cwd: server, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm', CGO_ENABLED: '0' }
})
