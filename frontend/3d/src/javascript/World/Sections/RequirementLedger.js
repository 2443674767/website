import {
    blogNode as node, blogButton as button, RequirementCatalog, requirementPage,
    requirementChatURL, requirementRefreshMs, requirementStates, groupRequirements
} from '../../blogClient.js'

function chatLink(text, href, style)
{
    const link = node('a', style, text)
    link.href = href
    return link
}

function entryRow(entry, expanded, chatURL)
{
    const row = node('article', 'requirement-entry')
    row.dataset.id = entry.id
    const meta = node('div', 'requirement-entry-meta')
    meta.append(node('span', 'requirement-number', '#' + entry.id))
    if(entry.state === 'queued' || entry.state === 'started')
    {
        const status = node('span', 'requirement-state', requirementStates[entry.state])
        status.dataset.state = entry.state
        meta.append(status)
    }
    const heading = node('h5')
    const title = chatLink(entry.title, chatURL(entry.id), 'requirement-chat-link')
    title.setAttribute('aria-label', entry.title + '，继续沟通')
    title.append(node('span', 'requirement-continue', '继续沟通 ↗'))
    heading.append(title)
    row.append(meta, heading)
    if(entry.result)
    {
        const copy = node('p', 'requirement-result', entry.result)
        if(entry.result.length > 180 || entry.result.split('\n').length > 3)
        {
            const details = node('details', 'requirement-full-result')
            details.open = expanded
            const summary = node('summary', '', '完整实现结果')
            row.append(node('p', 'requirement-excerpt', entry.result), details)
            details.append(summary, copy)
        }
        else row.append(copy)
    }
    else if(entry.state === 'finished') row.append(node('p', 'requirement-result', '尚未填写实现结果。'))
    return row
}

export function createRequirementLedger(content, preferred, onPage, chatURL = requirementChatURL)
{
    const ledger = node('section', 'requirement-ledger')
    ledger.setAttribute('aria-labelledby', 'requirement-ledger-title')
    const header = node('header', 'requirement-ledger-header')
    const heading = node('h3', '', '需求与版本')
    heading.id = 'requirement-ledger-title'
    header.append(heading, chatLink('＋ 提需求', chatURL(), 'requirement-submit'))

    const filters = node('div', 'requirement-filters')
    filters.setAttribute('role', 'group')
    filters.setAttribute('aria-label', '按需求状态筛选')
    const states = new Map()
    for(const [value, text] of [['','全部'], ['pending','待确认'], ['active','进行中'], ['finished','已实现']])
    {
        const control = button(text, () => changeFilters(value, value === 'finished' ? version.value : ''))
        filters.append(control)
        states.set(value, control)
    }
    const versionLabel = node('label', 'requirement-version', '发布版本')
    const version = node('select')
    version.add(new Option('全部版本', ''))
    version.addEventListener('change', () => changeFilters(version.value ? 'finished' : catalog.filters.state, version.value))
    versionLabel.append(version)
    const controls = node('div', 'requirement-controls')
    controls.append(filters, versionLabel)

    const records = node('div', 'requirement-records')
    const message = node('p', 'requirement-message', '正在载入需求…')
    message.setAttribute('role', 'status')
    const pager = node('div', 'requirement-pager')
    const newer = button('上一页', () => run('newer'))
    const older = button('下一页', () => run('older'))
    const retry = button('重试', () => run(retryAction))
    retry.hidden = newer.hidden = older.hidden = true
    pager.append(newer, older, retry)
    ledger.append(header, controls, records, message, pager)
    content.append(ledger)

    const readPage = (before, filters) => requirementPage(before, filters, 3)
    let catalog = new RequirementCatalog(readPage, preferred, {state:'', version:''})
    let pending = null
    let retryAction = 'load'
    let contentKey = ''
    let versionsKey = ''
    let closed = false

    function syncControls()
    {
        for(const [value, control] of states) control.setAttribute('aria-pressed', String(value === catalog.filters.state))
        version.value = catalog.filters.version
    }

    function changeFilters(state, release)
    {
        if(catalog.filters.state === state && catalog.filters.version === release) return
        catalog = new RequirementCatalog(readPage, null, {state, version: release})
        syncControls()
        records.replaceChildren()
        contentKey = ''
        newer.hidden = older.hidden = retry.hidden = true
        message.textContent = '正在载入需求…'
        run('load')
    }

    function render()
    {
        const {items, versions = []} = catalog.page
        // Older services may supply entries with a release before they supply a full directory.
        const available = [...new Set([...versions, ...items.map(item => item.version).filter(Boolean), catalog.filters.version].filter(Boolean))]
        const directoryKey = JSON.stringify(available)
        if(directoryKey !== versionsKey)
        {
            version.replaceChildren(new Option('全部版本', ''), ...available.map(v => new Option('v' + v, v)))
            versionsKey = directoryKey
            syncControls()
        }
        const groups = groupRequirements(items, available)
        const key = JSON.stringify(groups)
        if(key !== contentKey)
        {
            const scroll = records.scrollTop
            const expanded = new Set([...records.querySelectorAll('details[open]')].map(detail => detail.closest('article').dataset.id))
            const focus = records.contains(document.activeElement) ? document.activeElement : null
            const focusID = focus?.closest('article')?.dataset.id
            records.replaceChildren(...groups.map(group =>
            {
                const section = node('section', 'requirement-group')
                section.dataset.state = group.items[0].state
                const bar = node('div', 'requirement-group-bar')
                const label = node('h4', '', group.label)
                bar.append(label)
                if(group.items[0].state === 'finished') bar.append(node('span', '', '已实现'))
                section.append(bar, ...group.items.map(item => entryRow(item, expanded.has(String(item.id)), chatURL)))
                return section
            }))
            records.scrollTop = scroll
            if(focusID) records.querySelector('[data-id="' + focusID + '"] ' + (focus.tagName === 'SUMMARY' ? 'summary' : 'a'))?.focus({preventScroll: true})
            contentKey = key
        }
        newer.hidden = !catalog.history.length
        older.hidden = !catalog.page.next
        onPage?.(catalog)
        message.textContent = items.length ? '' : (catalog.filters.version || catalog.filters.state ? '没有符合条件的需求。' : '书架上还没有公开需求。')
    }

    async function run(action)
    {
        const requested = catalog
        if(closed || pending === requested) return
        pending = requested
        newer.disabled = older.disabled = retry.disabled = true
        try
        {
            await requested[action]()
            if(closed || requested !== catalog) return
            render()
            retry.hidden = true
            if(action !== 'load') records.scrollTo(0, 0)
        }
        catch
        {
            if(closed || requested !== catalog) return
            message.textContent = '需求暂时未能载入。'
            retryAction = action
            retry.hidden = false
        }
        finally
        {
            if(pending === requested)
            {
                pending = null
                newer.disabled = older.disabled = retry.disabled = false
            }
        }
    }

    syncControls()
    run('load')
    const timer = setInterval(() => {
        if(!document.hidden && (retry.hidden || retryAction === 'load')) run('load')
    }, requirementRefreshMs)
    return { close() { closed = true; clearInterval(timer) } }
}
