// Run against a development server serving the games page and a real arcade API.
// ARCADE_TEST_GAMES_URL=http://127.0.0.1:5173/games/ node --test test/room-social.browser.mjs
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import test from 'node:test'

const gamesURL = process.env.ARCADE_TEST_GAMES_URL
const requirePlaywright = createRequire(new URL('../../../tcp_comm/package.json', import.meta.url))

async function action(page, kind, click) {
    const received = page.waitForResponse(response => {
        if (!response.ok() || response.request().method() !== 'POST' || !response.url().includes('/api/world/')) return false
        return response.request().postDataJSON()?.action === kind
    })
    const [response] = await Promise.all([received, click()])
    return response.json()
}

for (const game of ['gomoku', 'connect4']) {
    test(game + ' seats can chat and start the next round together', { skip: !gamesURL }, async () => {
        const { chromium } = requirePlaywright('playwright')
        const browser = await chromium.launch({ channel: 'chrome', headless: true })
        try {
            const gomoku = game === 'gomoku'
            const contexts = await Promise.all([375, 390].map(width =>
                browser.newContext({ viewport: { width, height: 820 } })))
            const [host, guest] = await Promise.all(contexts.map(context => context.newPage()))
            for (const page of [host, guest]) {
                await page.goto(gamesURL + '#' + game)
                if (gomoku) await page.locator('.g-controls select').selectOption('online')
            }
            const created = await action(host, 'create', () => host.locator(gomoku ? '.g-create' : '.mp-create').click())
            await guest.locator(gomoku ? '.g-room input' : '.mp-code').fill(created.room)
            const joined = await action(guest, 'join', () =>
                guest.locator(gomoku ? '.g-room button:not([type=button])' : '.mp-join').click())
            assert.equal(joined.side, 2)

            async function sendText(from, to, text) {
                await from.locator('.room-chat-form input').fill(text)
                await action(from, 'chat', () => from.locator('.room-chat-form button').click())
                await to.locator('.room-messages').getByText(text, { exact: true }).waitFor()
            }
            await sendText(host, guest, '一起开局')
            await action(guest, 'chat', () => guest.getByRole('button', { name: '发送表情：庆祝' }).click())
            await host.locator('.room-messages').getByText('🎉', { exact: true }).waitFor()

            const moves = gomoku ? [0, 15, 1, 16, 2, 17, 3, 18, 4] : [0, 1, 0, 1, 0, 1, 0]
            for (const [i, cell] of moves.entries()) {
                const page = i % 2 ? guest : host
                await page.locator(gomoku ? '.g-status' : '.mp-status').filter({ hasText: '轮到你落子' }).waitFor()
                const button = gomoku ? '.g-board [data-i="' + cell + '"]' : '.mp-board [data-index="' + cell + '"]'
                await action(page, 'move', () => page.locator(button).click())
            }
            await guest.locator('.room-rematch').waitFor()
            await sendText(guest, host, '终局后仍在房内')
            await action(host, 'rematch', () => host.locator('.room-rematch').click())
            await host.locator('.room-rematch:disabled').waitFor()
            const next = await action(guest, 'rematch', () => guest.locator('.room-rematch').click())
            assert.equal(next.room, created.room)
            assert.equal(next.round, 2)
            assert.equal(next.status, 'playing')
            assert.equal(next.board.filter(Boolean).length, 0)

            await host.locator('.room-chat-seat').filter({ hasText: '第 2 局' }).waitFor()
            await guest.reload()
            await guest.locator('.room-chat-seat').filter({ hasText: '第 2 局 · 你是 2 号玩家' }).waitFor()
            await guest.locator('.room-messages').getByText('一起开局', { exact: true }).waitFor()
            const leaderboard = await host.evaluate(async id =>
                (await fetch('/api/world/arcade/ranks?game=' + id)).json(), game)
            assert.equal(leaderboard.me.score, 3)
        } finally {
            await browser.close()
        }
    })
}
