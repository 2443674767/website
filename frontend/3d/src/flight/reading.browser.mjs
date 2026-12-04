// Run with FLIGHT_TEST_URL pointing to Vite. Mutations stay inside the browser fixtures.
import assert from 'node:assert/strict'
import test from 'node:test'
import {createRequire} from 'node:module'
import {readFile} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'

const base = process.env.FLIGHT_TEST_URL
const require = createRequire(new URL('../../../../tcp_comm/package.json', import.meta.url))
test('island reading uses the public catalogs, visitor actions, original boards and contact targets', {skip:!base}, async () => {
    const {chromium} = require('playwright')
    const browser = await chromium.launch({channel:'chrome',args:['--use-angle=swiftshader','--enable-unsafe-swiftshader']})
    try {
        const page = await browser.newPage({viewport:{width:390,height:780}, hasTouch:true})
        await page.context().grantPermissions(['clipboard-read','clipboard-write'], {origin:new URL(base).origin})
        const errors = [], writes = []
        page.on('pageerror', error => errors.push(error.message))
        await page.route('**/reading-fixture', route => route.fulfill({contentType:'text/html', body:'<!doctype html><meta name="viewport" content="width=device-width"><main><dialog open><section id="host"></section></dialog></main>'}))
        const models = JSON.parse(await readFile(new URL('../../model-files.json', import.meta.url)))
        await page.route('**/api/assets', route => route.fulfill({json:{version:'fixture'}}))
        await page.route('**/api/releases/fixture/models?*', route => {
            const keys = new URL(route.request().url()).searchParams.getAll('name')
            return route.fulfill({json:{urls:Object.fromEntries(keys.map(key => [key,'https://zhangyuan.click/website/fixture/' + key]))}})
        })
        await page.route('**/website/fixture/*', route => route.fulfill({path:fileURLToPath(new URL('../../static/' + models[new URL(route.request().url()).pathname.split('/').at(-1)], import.meta.url))}))
        await page.route('**/chat/api/requirements?*', route => {
            const version = new URL(route.request().url()).searchParams.get('version') || '2.1'
            return route.fulfill({json:{versions:['2.1','2.0'],items:[{id:9,state:'finished',title:'版本 ' + version,result:'已公开的实现说明',version}]}})
        })
        const entry = {id:'abc',title:'开发手记',category:'开发',body:'原文 https://example.org/source 旧入口 https://www.zhangyuan.click/?map=default',createdAt:'2026-12-01T05:00:00Z',replyCount:1}
        await page.route('**/api/blog/**', route => {
            const req = route.request()
            const path = new URL(req.url()).pathname
            if(req.method() === 'POST') {
                writes.push([path,req.postDataJSON()])
                return route.fulfill({json:path.endsWith('/guestbook') ? {...entry,...req.postDataJSON()} : {views:1,likes:1,liked:path.endsWith('likes'),replyCount:1}})
            }
            const item = path.endsWith('/friends') ? {...entry,title:'来访者的博客',url:'https://example.org/'} : entry
            return route.fulfill({json:{items:path.endsWith('/friends') ? [item,{...entry,id:'def',title:'站内入口',url:'https://zhangyuan.click/'}] : [item]}})
        })
        await page.goto(new URL('reading-fixture',base).href)
        await page.evaluate(async () => {
            const {mountReading} = await import('/flight/reading.js')
            let ctrl
            window.mount = id => {
                ctrl?.abort()
                ctrl = new AbortController()
                const host = document.querySelector('#host')
                host.replaceChildren()
                mountReading(id, host, {signal:ctrl.signal,nickname:'飞行员',openFrame:(url,title) => { window.opened = [url,title] }})
            }
            window.mount('blog')
        })
        await page.getByRole('link',{name:'https://example.org/source'}).waitFor()
        assert.equal(await page.getByRole('link',{name:/map=default/}).count(),0)
        await page.getByText('评论（1）').click()
        await page.locator('.comment-group').waitFor()
        await page.getByLabel('评论内容').fill('好读')
        await page.getByLabel('昵称').fill('飞行员')
        await page.getByRole('button',{name:'发表评论'}).click()
        await page.getByText('评论已发表。').waitFor()
        assert(writes.some(([path,data]) => path.endsWith('/replies') && data.body === '好读'))
        await page.getByRole('button',{name:'访客留言',exact:true}).click()
        await page.getByRole('button',{name:'添加留言'}).click()
        await page.locator('.blog-form').getByLabel('昵称').fill('来访者')
        await page.getByLabel('留言文字').fill('从飞行岛来')
        await page.getByRole('button',{name:'提交留言'}).click()
        await page.getByText('留言已公开。').waitFor()
        await page.getByRole('button',{name:'友链公告栏',exact:true}).click()
        await page.getByRole('link',{name:'访问博客'}).waitFor()
        assert.equal(await page.getByRole('link',{name:'访问博客'}).getAttribute('target'),'_blank')
        await page.getByRole('button',{name:'站内入口'}).click()
        assert.equal(await page.getByRole('link',{name:'访问博客'}).count(),0)
        await page.getByRole('button',{name:'申请友链'}).click()
        await page.getByLabel('博客链接').waitFor()
        await page.evaluate(() => window.mount('requirements'))
        await page.getByText('已公开的实现说明').waitFor()
        await page.getByLabel('发布版本').selectOption('2.0')
        await page.getByRole('link',{name:/版本 2.0/}).click()
        assert.equal(await page.evaluate(() => window.opened[0]),'/chat/flight/#development/9')
        await page.getByRole('link',{name:/提需求/}).click()
        assert.equal(await page.evaluate(() => window.opened[0]),'/chat/flight/#development')
        await page.evaluate(() => window.mount('information'))
        assert.match(await page.getByRole('link',{name:/GitHub/}).getAttribute('href'),/github.com\/2443674767/)
        assert.match(await page.getByRole('link',{name:/CSDN/}).getAttribute('href'),/csdn.net\/qq_52640808/)
        assert.equal(await page.getByRole('link',{name:/163 邮箱/}).getAttribute('href'),'mailto:yuan_zhang_daxia@163.com')
        assert.equal(await page.getByLabel('微信号',{exact:true}).inputValue(),'yuan_zhang_daxia')
        await page.getByRole('button',{name:'复制微信号'}).click()
        await page.getByText('微信号已复制。').waitFor()
        assert.equal(await page.evaluate(() => navigator.clipboard.readText()),'yuan_zhang_daxia')
        await page.evaluate(() => window.mount('projects'))
        await page.waitForFunction(() => document.querySelector('#host img')?.naturalWidth > 0)
        await page.getByRole('button',{name:'播放滚动预览'}).click()
        await page.waitForFunction(() => document.querySelector('.flight-board-viewport').scrollTop > 0)
        await page.getByRole('button',{name:'结束滚动预览'}).click()
        await page.getByRole('button',{name:'2025 年度工作',exact:true}).click()
        await page.waitForFunction(() => document.querySelector('#host img')?.naturalWidth > 0)
        await page.getByRole('button',{name:'打开年度总结'}).click()
        assert.equal(await page.evaluate(() => window.opened[0]),'/work/2025work.html')
        await page.getByRole('button',{name:'2026 技术回顾',exact:true}).click()
        await page.getByRole('button',{name:'打开年度总结'}).click()
        assert.equal(await page.evaluate(() => window.opened[0]),'/work/2026work.html')
        await page.getByRole('button',{name:'实验室仿真地图',exact:true}).click()
        await page.getByRole('button',{name:'查看三维地图'}).click()
        await page.getByRole('button',{name:'重置视角'}).click()
        assert.equal(await page.locator('.flight-lab-map canvas').count(),1)
        await page.evaluate(() => window.mount('information'))
        assert.equal(await page.locator('.flight-lab-map canvas').count(),0)
        assert.equal(new URL(page.url()).pathname,'/reading-fixture')
        assert.deepEqual(errors,[])
    } finally { await browser.close() }
})
