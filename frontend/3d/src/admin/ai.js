import { blogNode as node, blogButton as button, blogDateTime } from '../javascript/blogClient.js'

const handoffStates = { queued: '等待领取', claimed: '已领取，等待确认', received: '开发窗口已收件' }

export function showAIAdmin(panel, request, signedOut)
{
    const toolbar = node('div', 'toolbar')
    const toggle = button('读取实时 AI 对话状态…', toggleSetting)
    const refresh = button('刷新', () => { loadSetting(); showList() })
    toggle.disabled = true
    const chat = node('a', '', '进入开发版聊天')
    chat.href = '/chat/#development'
    toolbar.append(toggle, refresh, chat)
    const status = node('p', 'status')
    status.setAttribute('role', 'status')
    const content = node('section', 'records')
    panel.append(toolbar, status, content)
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

    function showList()
    {
        const current = ++page
        status.textContent = ''
        content.replaceChildren(node('h2', '', '访客对话'))
        loadPage(current, 'ai/conversations', content, renderConversation, '目前还没有需求对话。')
    }

    function renderConversation(c)
    {
        const item = node('article', 'record')
        const meta = node('p', 'muted', c.username + ' · ' + (c.mode === 'general' ? '普通对话' : '开发版') + ' · ')
        meta.append(blogDateTime(c.updated_at))
        const actions = node('div', 'record-actions')
        actions.append(button('查看对话', () => showTurns(c)))
        item.append(node('h3', '', c.title), meta, actions)
        return item
    }

    function showTurns(c)
    {
        const current = ++page
        const actions = node('div', 'record-actions')
        actions.append(button('返回对话列表', showList), button('刷新交接状态', () => showTurns(c)))
        content.replaceChildren(actions, node('h2', '', c.title), node('p', 'muted', '访客 · ' + c.username))
        status.textContent = ''
        loadPage(current, 'ai/conversations/' + c.id + '/turns', content, t => renderTurn(c, t), '还没有对话记录。')
    }

    async function loadPage(current, path, list, renderItem, empty, before, more)
    {
        if(more) more.disabled = true
        const loading = node('p', 'muted', '正在加载…')
        list.append(loading)
        try
        {
            const data = await request(path + (before ? '?before=' + encodeURIComponent(before) : ''))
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

    function renderTurn(c, t)
    {
        const card = node('article', 'record')
        const meta = node('p', 'muted', '轮次 #' + t.id + ' · ')
        meta.append(blogDateTime(t.created_at))
        const reply = t.assistant_text || (t.status === 'pending' ? '正在回答…' : '本轮回复已中断。')
        card.append(meta, node('h3', '', '用户需求'), node('p', 'record-copy', t.user_text),
            node('h3', '', 'AI 回复'), node('p', 'record-copy', reply))
        if(t.handoff_id)
        {
            const receipt = node('p', 'muted', '交接 #' + t.handoff_id + ' · ' + handoffStates[t.handoff_state] + ' · ' + t.approved_by + ' · ')
            receipt.append(blogDateTime(t.approved_at))
            card.append(receipt, node('p', 'record-copy', t.brief))
        }
        else if(t.status === 'completed' && c.mode !== 'general')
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
                    const receipt = await request('ai/conversations/' + c.id + '/handoffs', { method: 'POST', data: { turn_id: t.id, brief } })
                    if(current !== page || !panel.isConnected) return
                    showTurns(c)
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
    showList()
}
