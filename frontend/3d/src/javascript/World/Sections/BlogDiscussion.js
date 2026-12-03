import '../../../style/blog-discussion.css'
import { blogRequest, blogNode as node, blogButton as button, blogDateTime } from '../../blogClient.js'

function browserID(storage)
{
    const key = 'bookshop-visitor'
    const fallback = crypto.randomUUID()
    try
    {
        const cache = window[storage]
        const existing = cache.getItem(key)
        if(existing) return existing
        cache.setItem(key, fallback)
    }
    catch { /* Storage may be disabled. Keep this identifier for the current page. */ }
    return fallback
}

function feedback()
{
    const status = node('p', 'comment-status')
    status.setAttribute('role', 'status')
    return status
}

let visitor, visit
export function discussion(kind, entry)
{
    visitor ??= browserID('localStorage')
    visit ??= browserID('sessionStorage')
    const root = node('section', 'blog-discussion')
    const bar = node('div', 'blog-discussion-bar')
    const views = node('span')
    const like = button('点赞', () => loadStats('likes'))
    const status = feedback()
    const thread = createThread(kind, entry, false)
    bar.append(views, like)
    root.append(bar, status, thread.element)
    loadStats('views')
    return root

    async function loadStats(action)
    {
        like.disabled = true
        status.replaceChildren()
        try
        {
            const data = action === 'views' ? { visitor, visit } : { visitor }
            const stats = await blogRequest(kind + '/' + entry.id + '/' + action, { method: 'POST', data })
            views.textContent = '浏览 ' + stats.views + ' 次'
            like.textContent = (stats.liked ? '已点赞 ' : '点赞 ') + stats.likes
            like.disabled = stats.liked
            like.setAttribute('aria-pressed', String(stats.liked))
            thread.updateStats(stats)
        }
        catch(error)
        {
            status.append(error.status ? error.message : '互动信息加载失败。', button('重试', () => loadStats(action)))
        }
    }
}

export function commentThread(kind, entry, { admin = false } = {})
{
    return createThread(kind, entry, admin).element
}

// Both levels use the same cursor and retry logic. A refresh supersedes any older page in flight.
function pagedComments(path, rootId, term, render)
{
    const element = node('div', 'comment-page')
    const list = node('div', 'comment-list')
    const more = button('加载更多' + term, () => load(cursor), 'comment-link')
    const status = feedback()
    let cursor = ''
    let version = 0
    more.hidden = true
    element.append(list, status, more)
    return { element, refresh: () => load(''), ensureLoaded: () => { if(!version) load('') } }

    async function load(before)
    {
        const current = ++version
        const query = new URLSearchParams()
        if(rootId) query.set('root', rootId)
        if(before) query.set('before', before)
        more.disabled = true
        list.setAttribute('aria-busy', 'true')
        status.textContent = '正在加载…'
        try
        {
            const page = await blogRequest(path + (query.size ? '?' + query : ''))
            if(current !== version) return
            const rows = page.items.map(render)
            if(!before) list.replaceChildren()
            list.append(...rows)
            cursor = page.next
            more.hidden = !cursor
            more.textContent = '加载更多' + term
            status.textContent = list.childElementCount ? '' : '暂无' + term + '。'
        }
        catch(error)
        {
            if(current !== version) return
            cursor = before
            more.hidden = false
            more.textContent = '重新加载' + term
            status.textContent = error.status ? error.message : term + '加载失败。'
        }
        finally
        {
            if(current === version)
            {
                list.removeAttribute('aria-busy')
                more.disabled = false
            }
        }
    }
}

function createThread(kind, entry, admin)
{
    const path = kind + '/' + entry.id + '/replies'
    const term = kind === 'guestbook' ? '回复' : '评论'
    const element = node('details', 'comment-thread')
    const summary = node('summary')
    const heading = node('span', 'comment-heading', term)
    const authorNotice = node('span', 'comment-author-notice', '作者已回复')
    let replyCount
    summary.append(heading, authorNotice)
    updateStats(entry)

    const page = pagedComments(path, '', term, renderThread)
    const form = node('form', 'comment-form')
    const nickname = node('input')
    nickname.name = 'title'
    nickname.required = true
    nickname.maxLength = 30
    nickname.autocomplete = 'nickname'
    const body = node('textarea')
    body.name = 'body'
    body.maxLength = 500
    body.required = true
    body.rows = 2
    const targetLine = node('div', 'comment-target')
    const targetLabel = node('span')
    const cancel = button('取消回复', () => { selectTarget(null); body.focus() }, 'comment-link')
    targetLine.append(targetLabel, cancel)
    targetLine.hidden = true
    form.append(targetLine)
    if(admin) form.append(node('strong', 'comment-writer', '以作者身份回复'))
    else form.append(labelField('昵称', nickname))
    form.append(labelField(term + '内容', body))
    const submit = node('button', 'comment-submit', '发表' + term)
    const status = feedback()
    form.append(submit, status)
    element.append(summary, page.element, form)
    let target
    let key = crypto.randomUUID()
    form.addEventListener('input', () => { key = crypto.randomUUID() })
    element.addEventListener('toggle', () => { if(element.open) page.ensureLoaded() })
    form.addEventListener('submit', publish)
    return { element, updateStats }

    function updateStats(stats)
    {
        if(stats.authorReplied || element.dataset.authorReplied === 'true') element.dataset.authorReplied = 'true'
        authorNotice.hidden = element.dataset.authorReplied !== 'true'
        if(Number.isInteger(stats.replyCount))
        {
            replyCount = Math.max(replyCount ?? 0, stats.replyCount)
            heading.textContent = term + '（' + replyCount + '）'
        }
    }

    function labelField(text, input)
    {
        const label = node('label', '', text)
        label.append(input)
        return label
    }

    function selectTarget(next)
    {
        target = next
        key = crypto.randomUUID()
        targetLine.hidden = !next
        targetLabel.textContent = next ? '回复 @' + next.name : ''
        submit.textContent = next ? '发表回复' : '发表' + term
    }

    async function publish(event)
    {
        event.preventDefault()
        if(submit.disabled) return
        const selected = target
        const data = { body: body.value, key }
        if(!admin) data.title = nickname.value
        if(selected) data.parentId = selected.id
        submit.disabled = body.disabled = nickname.disabled = cancel.disabled = true
        status.textContent = '正在发表…'
        try
        {
            await blogRequest((admin ? 'admin/' : '') + path, { method: 'POST', data })
            body.value = ''
            selectTarget(null)
            status.textContent = (selected ? '回复' : term) + '已发表。'
            updateStats({ authorReplied: admin, replyCount: replyCount === undefined ? undefined : replyCount + 1 })
            if(selected) await selected.afterReply()
            else await page.refresh()
        }
        catch(error) { status.textContent = error.status ? error.message : '提交失败，请重试。' }
        finally { submit.disabled = body.disabled = nickname.disabled = cancel.disabled = false }
    }

    function renderThread(item)
    {
        const block = node('div', 'comment-group')
        let count = item.childCount ?? 0
        const branch = node('details', 'comment-branch')
        const disclosure = node('summary')
        const children = pagedComments(path, item.id, '回复', child => renderComment(child, afterReply))
        branch.append(disclosure, children.element)
        branch.addEventListener('toggle', () => { if(branch.open) children.ensureLoaded() })
        const rootComment = renderComment(item, afterReply, true)
        updateLabel()
        block.append(rootComment, branch)
        return block

        function updateLabel()
        {
            branch.hidden = !count
            disclosure.textContent = count + ' 条回复'
        }

        async function afterReply()
        {
            if(!element.contains(block)) return page.refresh()
            count++
            if(admin && !item.author) rootComment.querySelector('.comment-replied').hidden = false
            updateLabel()
            branch.open = true
            await children.refresh()
        }
    }

    function renderComment(item, afterReply, topLevel = false)
    {
        const row = node('article', 'comment-row')
        const name = item.title || (item.author ? '作者' : '访客')
        const initial = node('span', 'comment-avatar', Array.from(name.trim())[0] || '访')
        initial.setAttribute('aria-hidden', 'true')
        if(item.author) row.classList.add('comment-by-author')
        const details = node('div', 'comment-detail')
        const meta = node('div', 'comment-meta')
        meta.append(node('strong', '', name))
        if(topLevel && item.pinned) meta.append(node('span', 'comment-pin-badge', '置顶'))
        if(item.author) meta.append(node('span', 'comment-author-badge', '作者'))
        else
        {
            const replied = node('span', 'comment-replied', '作者已回复')
            replied.hidden = !item.authorReplied
            meta.append(replied)
        }
        if(item.replyToName) meta.append(node('span', 'comment-addressee', '回复 @' + item.replyToName))
        const respond = button('回复', () =>
        {
            if(submit.disabled) return
            selectTarget({ id: item.id, name, afterReply })
            body.focus()
        }, 'comment-link')
        respond.setAttribute('aria-label', '回复 ' + name)
        const actions = node('div', 'comment-actions')
        actions.append(respond)
        details.append(meta, blogDateTime(item.createdAt, 'comment-time'), node('p', 'comment-body', item.body), actions)
        if(admin && topLevel)
        {
            const action = item.pinned ? '取消置顶' : '置顶' + term
            const pinStatus = feedback()
            const pin = button(action, async () =>
            {
                pin.disabled = true
                pinStatus.textContent = '正在更新…'
                try
                {
                    await blogRequest('admin/' + path + '/' + item.id + '/pin', { method: 'PUT', data: { pinned: !item.pinned } })
                    pinStatus.textContent = '已更新。'
                    await page.refresh()
                }
                catch(error) { pinStatus.textContent = error.status ? error.message : '更新失败，请重试。' }
                finally { pin.disabled = false }
            }, 'comment-link')
            actions.append(pin)
            details.append(pinStatus)
        }
        row.append(initial, details)
        return row
    }
}
