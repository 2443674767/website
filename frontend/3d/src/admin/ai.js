import { blogNode as node, blogButton as button, blogDateTime } from '../javascript/blogClient.js'

const handoffStates = { queued: '等待领取', claimed: '已领取，等待确认', received: '开发窗口已收件' }
const usersURL = '/admin/?view=ai'

// A local calendar day can span 23 or 25 hours across a clock change.
function localDay(date)
{
    return Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86400000
}

export function showAIAdmin(panel, request, signedOut)
{
    const toolbar = node('div', 'toolbar')
    const toggle = button('读取实时 AI 对话状态…', toggleSetting)
    const refresh = button('刷新', () => { loadSetting(); showSelected() })
    toggle.disabled = true
    const chat = node('a', '', '进入开发版聊天')
    chat.href = '/chat/#development'
    const sources = { ai: 'AI 私聊', map: '地图频道', channel: '聊天室频道', direct: '用户私信', webmaster: '站长留言' }
    const source = node('select')
    source.setAttribute('aria-label', '聊天记录范围')
    for(const [key, label] of Object.entries(sources))
    {
        const option = node('option', '', label)
        option.value = key
        source.append(option)
    }
    const query = new URLSearchParams(location.search)
    const requestedSource = query.get('source')
    source.value = Object.hasOwn(sources, requestedSource) ? requestedSource : 'ai'
    source.addEventListener('change', () => {
        location.assign(usersURL + (source.value === 'ai' ? '' : '&source=' + source.value))
    })
    toolbar.append(source, toggle, refresh, chat)
    const status = node('p', 'status')
    status.setAttribute('role', 'status')
    const content = node('section', 'records')
    panel.append(toolbar, status, content)
    let archive
    let enabled
    let page = 0
    let settingRequest = 0

    function report(error)
    {
        if(!panel.isConnected) return
        if(error.status === 401) signedOut(error.message)
        else status.textContent = error.message || '读取失败，请重试。'
    }

    function renderSetting(value)
    {
        enabled = value
        toggle.disabled = false
        toggle.textContent = enabled ? '实时 AI 对话已开启 · 点击关闭' : '实时 AI 对话已关闭 · 点击开启'
        toggle.setAttribute('aria-pressed', String(enabled))
    }

    async function loadSetting()
    {
        const current = ++settingRequest
        toggle.disabled = true
        try
        {
            const data = await request('ai/settings')
            if(current === settingRequest) renderSetting(data.enabled)
        }
        catch(error) { if(current === settingRequest) report(error) }
    }

    async function toggleSetting()
    {
        ++settingRequest
        refresh.disabled = toggle.disabled = true
        status.textContent = ''
        try
        {
            const data = await request('ai/settings', { method: 'PUT', data: { enabled: !enabled } })
            renderSetting(data.enabled)
        }
        catch(error) { report(error); await loadSetting() }
        finally { refresh.disabled = false }
    }

    function showSelected()
    {
        const kind = source.value
        if(kind === 'ai')
        {
            archive ??= createArchive()
            archive.refresh()
            return
        }
        const current = ++page
        status.textContent = ''
        content.replaceChildren(node('h2', '', sources[kind]))
        const path = kind === 'map' ? 'ai/map-messages' : 'ai/messages?kind=' + kind
        loadPage(current, path, content, m => {
            const card = node('article', 'record')
            const map = kind === 'map'
            const sender = map ? m.name : m.sender
            const room = map ? m.channel_name || m.channel_id : m.source
            const meta = node('p', 'muted', room + ' · ' + sender + ' · ')
            meta.append(blogDateTime(map ? new Date(m.time).toISOString() : m.created_at))
            const mediaTypes = {photo: '图片', audio: '语音', file: '文件'}
            const text = m.text || (m.sticker ? '表情 · ' + m.sticker : mediaTypes[m.kind] || m.kind)
            card.append(meta, node('p', 'record-copy', text || ''))
            if(kind === 'channel' && (m.kind === 'photo' || m.kind === 'audio'))
            {
                const media = node(m.kind === 'photo' ? 'img' : 'audio')
                if(m.kind === 'photo')
                {
                    media.alt = sender + '发送的图片'
                    media.loading = 'lazy'
                    media.style.maxWidth = '100%'
                }
                else
                {
                    media.controls = true
                    media.preload = 'none'
                }
                media.src = '/api/blog/admin/ai/messages/' + encodeURIComponent(m.id) + '/media'
                card.append(media)
            }
            return card
        }, '暂无聊天记录。')
    }

    function createArchive()
    {
        const layout = node('div', 'ai-inbox')
        const sidebar = node('nav', 'ai-users')
        sidebar.setAttribute('aria-label', 'AI 对话用户')
        const search = node('input', 'ai-search')
        search.type = 'search'
        search.placeholder = '搜索用户'
        search.setAttribute('aria-label', '搜索用户')
        const userLinks = node('div', 'ai-user-links')
        sidebar.append(node('h2', '', '对话用户'), search, userLinks)
        const detail = node('section', 'ai-detail')
        layout.append(sidebar, detail)
        content.replaceChildren(layout)
        let users
        let usersRequest = 0
        let userID = null

        search.addEventListener('input', () => renderUsers())
        layout.addEventListener('click', event => {
            const link = event.target.closest('a[data-archive-link]')
            if(!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return
            event.preventDefault()
            if(location.href !== link.href) history.pushState(null, '', link.href)
            showUser(true)
        })

        async function loadUsers()
        {
            const current = ++usersRequest
            if(!users) userLinks.replaceChildren(node('p', 'muted', '正在读取用户…'))
            try
            {
                const { items } = await request('ai/users')
                if(current !== usersRequest || !panel.isConnected) return
                const initial = !users
                users = items.slice().sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))
                renderUsers()
                if(initial) userLinks.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' })
            }
            catch(error)
            {
                if(current !== usersRequest || !panel.isConnected) return
                report(error)
                if(!users) userLinks.replaceChildren(button('重新读取用户', loadUsers))
            }
        }

        function renderUsers()
        {
            if(!users) return
            const filter = search.value.trim().toLocaleLowerCase()
            const today = localDay(new Date())
            const groups = new Map()
            for(const user of users)
            {
                if(!user.label.toLocaleLowerCase().includes(filter)) continue
                const days = today - localDay(new Date(user.updated_at))
                const period = days <= 0 ? '今天' : days < 7 ? '7天内' : days < 30 ? '30天内' : '更早'
                if(!groups.has(period))
                {
                    const group = node('section', 'ai-user-group')
                    group.append(node('h3', '', period))
                    groups.set(period, group)
                }
                const link = node('a', 'ai-user')
                link.href = usersURL + '&user=' + encodeURIComponent(user.id)
                link.dataset.archiveLink = user.id
                if(user.id === userID) link.setAttribute('aria-current', 'page')
                link.append(node('span', '', user.label), node('small', '', user.turn_count + ' 轮'))
                link.title = '最近聊天 · ' + blogDateTime(user.updated_at).textContent
                groups.get(period).append(link)
            }
            userLinks.replaceChildren(...groups.values())
            if(!groups.size) userLinks.append(node('p', 'muted', filter ? '没有匹配的用户。' : '暂无 AI 对话用户。'))
        }

        function showUser(focus = false)
        {
            const current = ++page
            const previousID = userID
            userID = new URLSearchParams(location.search).get('user')
            status.textContent = ''
            layout.classList.toggle('has-user', userID !== null)
            const links = userLinks.querySelectorAll('.ai-user')
            for(const link of links)
            {
                if(link.dataset.archiveLink === userID) link.setAttribute('aria-current', 'page')
                else link.removeAttribute('aria-current')
            }

            if(userID === null)
            {
                document.title = 'AI 私聊记录 · 博客书屋管理'
                const idle = node('div', 'ai-idle')
                idle.append(node('h2', '', 'AI 私聊记录'), node('p', 'muted', '从左侧选择用户，查看与 AI 的对话。'))
                detail.replaceChildren(idle)
                if(focus) (Array.from(links).find(link => link.dataset.archiveLink === previousID) || search).focus({ preventScroll: true })
                return
            }
            const back = node('a', 'ai-back', '返回用户列表')
            document.title = 'AI 私聊记录 · 博客书屋管理'
            back.href = usersURL
            back.dataset.archiveLink = ''
            const heading = node('h2', '', '聊天记录')
            heading.tabIndex = -1
            const header = node('header', 'ai-detail-header')
            header.append(back, heading)
            const reading = node('div', 'ai-reading')
            const pager = node('div', 'ai-history-controls')
            const timeline = node('div', 'ai-timeline')
            reading.append(pager, timeline)
            detail.replaceChildren(header, reading)
            if(focus || document.activeElement === document.body) heading.focus({ preventScroll: true })
            if(!/^[a-f0-9]{64}$/.test(userID))
            {
                pager.textContent = '用户链接无效。'
                return
            }
            const path = 'ai/users/' + userID + '/turns'
            loadTurns()

            async function loadTurns(before)
            {
                const more = pager.querySelector('button')
                const restoreFocus = more && document.activeElement === more
                if(more) more.disabled = true
                else pager.textContent = '正在读取记录…'
                try
                {
                    const { label, items, next } = await request(path + (before ? '?before=' + encodeURIComponent(before) : ''))
                    if(current !== page || !panel.isConnected) return
                    heading.textContent = label + '的聊天记录'
                    document.title = heading.textContent + ' · 博客书屋管理'
                    const anchor = timeline.firstElementChild
                    const previousTop = anchor?.getBoundingClientRect().top
                    const turns = items.reverse().map(t => renderTurn(t, label))
                    timeline.prepend(...turns)
                    if(!before && !turns.length) timeline.append(node('p', 'muted', '该用户还没有对话记录。'))
                    pager.replaceChildren()
                    if(next) pager.append(button('加载更早记录', () => loadTurns(next)))
                    if(before && anchor)
                    {
                        reading.scrollTop += anchor.getBoundingClientRect().top - previousTop
                        if(restoreFocus && document.activeElement === document.body) anchor.focus({ preventScroll: true })
                    }
                    else reading.scrollTop = reading.scrollHeight
                }
                catch(error)
                {
                    if(current !== page || !panel.isConnected) return
                    if(error.status === 401) return report(error)
                    pager.replaceChildren(node('p', 'muted', error.status === 404 ? '找不到该用户。' : '聊天记录读取失败。'))
                    if(error.status !== 404) pager.append(button('重新读取记录', () => loadTurns(before)))
                }
            }
        }

        return { showUser, refresh() { loadUsers(); showUser() } }
    }

    async function loadPage(current, path, list, renderItem, empty, before, more)
    {
        if(more) more.disabled = true
        const loading = node('p', 'muted', '正在加载…')
        list.append(loading)
        try
        {
            const data = await request(path + (before ? (path.includes('?') ? '&before=' : '?before=') + encodeURIComponent(before) : ''))
            if(page !== current || !panel.isConnected) return
            more?.remove()
            list.append(...data.items.map(renderItem))
            if(!before && !data.items.length) list.append(node('p', 'muted', empty))
            if(data.next)
            {
                const next = button('加载更多', () => loadPage(current, path, list, renderItem, empty, data.next, next))
                list.append(next)
            }
        }
        catch(error)
        {
            if(current !== page) return
            report(error)
            if(more) more.disabled = false
            else list.append(button('重试', function() { this.remove(); loadPage(current, path, list, renderItem, empty, before) }))
        }
        finally { loading.remove() }
    }

    function renderTurn(t, label)
    {
        const card = node('article', 'ai-turn')
        card.tabIndex = -1
        const meta = node('p', 'muted', (t.mode === 'general' ? '普通对话' : '开发版') + ' · ')
        meta.append(blogDateTime(t.created_at))
        const reply = t.assistant_text || (t.status === 'pending' ? '正在回答…' : '本轮回复已中断。')
        const question = node('div', 'ai-bubble from-user')
        question.append(node('strong', '', label), node('p', 'record-copy', t.user_text))
        const answer = node('div', 'ai-bubble')
        answer.append(node('strong', '', 'AI 回复'), node('p', 'record-copy', reply))
        card.append(meta, question, answer)
        if(t.handoff_id)
        {
            const receipt = node('p', 'muted', '交接 #' + t.handoff_id + ' · ' + handoffStates[t.handoff_state] + ' · ' + t.approved_by + ' · ')
            receipt.append(blogDateTime(t.approved_at))
            card.append(receipt, node('p', 'record-copy', t.brief))
        }
        else if(t.status === 'completed' && t.mode === 'development')
        {
            const form = node('form', 'handoff-form')
            const input = node('textarea')
            input.required = true
            input.maxLength = 2000
            const label = node('label', '', '站长开发说明')
            label.append(input)
            const submit = node('button', 'primary', '交给 AI 开发')
            submit.type = 'submit'
            form.append(label, submit)
            form.hidden = true
            const select = button('选择此轮需求', () => {
                form.hidden = !form.hidden
                select.setAttribute('aria-expanded', String(!form.hidden))
                if(!form.hidden) input.focus()
            })
            select.setAttribute('aria-expanded', 'false')
            form.addEventListener('submit', async event =>
            {
                event.preventDefault()
                if(submit.disabled) return
                const brief = input.value.trim()
                if(!brief) { input.focus(); return }
                submit.disabled = select.disabled = true
                const current = page
                try
                {
                    const receipt = await request('ai/conversations/' + t.conversation_id + '/handoffs', { method: 'POST', data: { turn_id: t.id, brief } })
                    if(current !== page || !panel.isConnected) return
                    archive.showUser()
                    status.textContent = '已交给 AI 开发，交接编号 #' + receipt.id + '。'
                }
                catch(error) { if(current === page) report(error) }
                finally { submit.disabled = select.disabled = false }
            })
            const actions = node('div', 'record-actions')
            actions.append(select)
            card.append(actions, form)
        }
        return card
    }

    loadSetting()
    showSelected()
    return () => archive?.showUser(true)
}
