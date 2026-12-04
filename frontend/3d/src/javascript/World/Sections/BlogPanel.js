import '../../../style/blog.css'
import { discussion } from './BlogDiscussion.js'
import { blogRequest, blogNode as node, blogButton as button, blogDate, blogDateTime, websiteUrl, avatarSource, prepareAvatar } from '../../blogClient.js'

const views = {
    posts: { title: '馆藏文章', empty: '新文章发布后，会摆上这里的书架。' },
    friends: { title: '友链公告栏', empty: '新的友链公告会贴在这里。' },
    guestbook: { title: '访客留言簿', empty: '留下第一条留言吧。' }
}

export function createBlogPanel(tabs, reader, releaseDriving, onNotices, shelf)
{
    return createBookReader(tabs, {reader, releaseDriving, onNotices, shelf})
}

export function createBookReader(tabs, { host, signal, nickname, reader, releaseDriving, onNotices, shelf, linkURL = websiteUrl })
{
    const dialog = node(host ? 'section' : 'dialog', host ? 'blog flight-book' : 'blog')
    const header = node('header', 'blog-header')
    const title = node('h2', '', '博客书屋')
    title.id = host ? 'flight-blog-title' : 'blog-title'
    dialog.setAttribute('aria-labelledby', title.id)
    const close = button('返回场景', () => dialog.close(), 'blog-close')
    close.autofocus = true
    const navigation = node('nav', 'blog-nav')
    navigation.setAttribute('aria-label', '阅读栏目')
    const nav = new Map(tabs.map(([id, label]) =>
    {
        const tab = button(label, () => { if(activeSection !== id) show(id) })
        navigation.append(tab)
        return [id, tab]
    }))
    header.append(title, navigation)
    if(!host) header.append(close)
    const content = node('section', 'blog-content')
    const status = node('p', 'blog-status')
    status.setAttribute('role', 'status')
    dialog.append(header, content)
    const parent = host || document.querySelector('main')
    parent.append(dialog)

    const stage = node('div', 'magic-stage')
    const pageText = node('div', 'magic-pages')
    stage.append(pageText)
    if(host) stage.dataset.phase = 'open'
    let current = 0
    let sending = false
    let activeSection = null
    let changePage
    let touchStart
    stage.addEventListener('pointerdown', event =>
    {
        touchStart = event.isPrimary && event.pointerType === 'touch' ? { x: event.clientX, y: event.clientY } : null
    })
    stage.addEventListener('pointercancel', () => { touchStart = null })
    stage.addEventListener('pointerup', event =>
    {
        if(!touchStart || !event.isPrimary) return
        const dx = event.clientX - touchStart.x
        const dy = event.clientY - touchStart.y
        touchStart = null
        if(Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.6) changePage?.(dx < 0 ? 1 : -1)
    })
    const compact = matchMedia('(max-width: 880px)')
    let railButtons = {}
    function toggleRail(name)
    {
        const previous = content.dataset.rail
        content.dataset.rail = name || ''
        for(const [key, control] of Object.entries(railButtons))
            control.setAttribute('aria-expanded', String(key === name))
        if(name) content.querySelector('#book-' + name + ' .rail-close')?.focus()
        else if(previous && compact.matches) railButtons[previous]?.focus()
    }
    if(!host) compact.addEventListener('change', () => toggleRail(''))

    if(!host) for(const eventName of ['keydown', 'keyup', 'mousewheel'])
        dialog.addEventListener(eventName, event => event.stopPropagation(), { passive: eventName === 'mousewheel' })
    dialog.addEventListener('cancel', event =>
    {
        if(sending) event.preventDefault()
        else if(content.dataset.rail)
        {
            event.preventDefault()
            toggleRail('')
        }
    })
    function endReading()
    {
        current++
        activeSection = null
        changePage = null
        reader?.stop()
        shelf?.close()
    }
    dialog.addEventListener('close', () => { if(!dialog.open) endReading() })
    signal?.addEventListener('abort', endReading, { once: true })

    function openPages(id, entry)
    {
        if(id === 'friends')
        {
            const notice = entry ? renderNotice(entry, linkURL) : node('p', 'notice-empty', views.friends.empty)
            pageText.replaceChildren(notice)
            return
        }
        const left = node('div', 'magic-page magic-page-title')
        const right = node('div', 'magic-page magic-page-copy')
        const meta = entry && id !== 'guestbook'
            ? [entry.category, blogDate.format(new Date(entry.createdAt))].filter(Boolean).join(' · ')
            : ''
        const caption = node('p', 'magic-page-caption', entry && id === 'guestbook' ? '访客留言簿' : views[id].title)
        const heading = node('h3', '', entry?.title || views[id].title)
        left.append(caption, heading)
        if(entry && id === 'guestbook') left.append(blogDateTime(entry.createdAt, 'magic-page-meta'))
        else if(meta) left.append(node('p', 'magic-page-meta', meta))
        const copy = node('p')
        const text = entry?.body || views[id].empty
        if(id === 'posts')
        {
            for(const part of text.split(/(https?:\/\/[^\s<>]+)/gu))
            {
                if(!linkURL(part)) { copy.append(part); continue }
                const link = node('a', 'magic-source-link', part)
                link.href = part
                link.target = '_blank'
                link.rel = 'noopener noreferrer'
                copy.append(link)
            }
        }
        else copy.textContent = text
        right.append(copy)
        if(entry?.body) right.tabIndex = 0
        pageText.replaceChildren(left, right)
    }

    function show(id, preferred, notice = '')
    {
        if(signal?.aborted || sending) return
        const reuseBook = ['posts', 'guestbook'].includes(activeSection) && ['posts', 'guestbook'].includes(id)
        shelf?.close()
        activeSection = id
        title.textContent = id === 'requirements' ? '起点广场' : '博客书屋'
        const revision = ++current
        content.dataset.rail = ''
        railButtons = {}
        status.textContent = notice
        content.replaceChildren()
        dialog.classList.toggle('blog-notices', id === 'friends')
        for(const [key, tab] of nav) tab.setAttribute('aria-pressed', String(id === key))

        dialog.classList.toggle('blog-requirements', id === 'requirements')
        if(id === 'requirements')
        {
            changePage = null
            reader.stop()
            shelf.open(content, preferred)
            dialog.scrollTop = 0
            return
        }

        const list = node('div', 'magic-spines')
        list.setAttribute('aria-label', views[id].title)
        const load = node('p', 'blog-list-status', '正在载入…')
        load.setAttribute('role', 'status')
        const more = button('加载更多', () => fetchPage(cursor), 'blog-more')
        more.hidden = true
        let cursor = ''
        let selectedID = null
        let items = []
        changePage = direction =>
        {
            if(id === 'friends' || !selectedID) return
            const position = items.findIndex(entry => entry.id === selectedID)
            if(position >= 0 && items[position + direction]) select(items[position + direction])
        }

        const makeRail = (name, heading, tabLabel) =>
        {
            const panel = node('aside', 'book-rail book-' + name)
            panel.id = 'book-' + name
            panel.setAttribute('aria-label', heading)
            const bar = node('div', 'rail-header')
            const dismiss = button('收起', () => toggleRail(''), 'rail-close')
            bar.append(node('h3', '', heading), dismiss)
            const scroll = node('div', 'rail-scroll')
            panel.append(bar, scroll)
            const tab = button(tabLabel, () => toggleRail(name), 'rail-tab tab-' + name)
            tab.setAttribute('aria-controls', panel.id)
            tab.setAttribute('aria-expanded', 'false')
            railButtons[name] = tab
            return { panel, scroll, tab }
        }
        const index = makeRail('index', { posts:'文章目录', guestbook:'留言书签', friends:'友链索引' }[id], '书签')
        const margin = makeRail('margin', '页边批注', '批注')
        const activity = node('div')
        const backdrop = button('收起侧栏', () => toggleRail(''), 'rail-backdrop')
        backdrop.tabIndex = -1
        index.scroll.append(list, load, more)
        margin.scroll.append(activity)
        if(id !== 'posts') margin.scroll.append(submissionForm(id))
        margin.scroll.append(status)
        pageText.replaceChildren()
        content.append(index.panel, stage, margin.panel, index.tab, margin.tab, backdrop)
        if(!reuseBook) reader?.summon(stage, id)
        else reader?.measure()

        async function fetchPage(after = '')
        {
            more.disabled = true
            load.textContent = '正在载入…'
            try
            {
                const query = new URLSearchParams()
                if(after) query.set('before', after)
                const page = await blogRequest(id + (after ? '?' + query : ''), { signal })
                if(current !== revision) return
                const seen = new Set(items.map(entry => entry.id))
                const fresh = page.items.filter(entry => !seen.has(entry.id))
                items = [...items, ...fresh]
                cursor = page.next || ''
                more.hidden = !cursor
                more.disabled = false
                load.textContent = ''

                if(id === 'friends') onNotices?.(items.slice(0, 3))
                list.append(...fresh.map(entry =>
                {
                    const card = button(entry.title, () => select(entry), 'magic-spine')
                    card.dataset.id = entry.id
                    if(entry.pinned) card.prepend(node('span', 'book-list-badge', '置顶'))
                    if(entry.authorReplied) card.append(node('span', 'book-list-badge', '作者已回复'))
                    card.setAttribute('aria-pressed', String(entry.id === selectedID))
                    return card
                }))
                if(!selectedID && (preferred || items.length)) select(preferred || items[0], false)
                if(!items.length && !selectedID)
                {
                    openPages(id)
                    if(reuseBook) reader?.turnPage()
                }
            }
            catch(error)
            {
                if(current !== revision) return
                load.textContent = error.status ? error.message : '暂时无法载入，请稍后重试。'
                if(after)
                {
                    more.disabled = false
                }
                else
                {
                    load.append(' ', button('重试', () => show(id)))
                }
            }
        }

        function select(entry, animate = true)
        {
            if(!host && animate && compact.matches) toggleRail('')
            if(selectedID === entry.id) return
            const direction = items.findIndex(item => item.id === entry.id) < items.findIndex(item => item.id === selectedID) ? -1 : 1
            selectedID = entry.id
            for(const card of list.children) card.setAttribute('aria-pressed', String(card.dataset.id === selectedID))
            openPages(id, entry)
            const thread = discussion(id, entry)
            if(nickname) thread.querySelector('[autocomplete="nickname"]').value = nickname
            activity.replaceChildren(thread)
            if(id === 'friends')
            {
                if(animate) reader?.summon(stage, id)
            }
            else if(animate || reuseBook) reader?.turnPage(direction)
        }

        fetchPage()
        dialog.scrollTop = 0
    }

    function submissionForm(id)
    {
        const section = node('div', 'guest-entry')
        const friend = id === 'friends'
        const open = button(friend ? '申请友链' : '添加留言', () =>
        {
            form.hidden = false
            open.hidden = true
            form.querySelector('input').focus()
        }, 'blog-primary')
        const form = node('form', 'blog-form')
        form.hidden = true
        const fields = friend ? [
            ['title', '用户名', 60], ['url', '博客链接', 500, 'url'],
            ['body', '标语', 200], ['avatar', '头像网址（HTTPS）', 1000, 'url']
        ] : [['title', '昵称', 30], ['body', '留言文字', 500]]
        for(const [name, label, max, type = 'text'] of fields)
        {
            const row = node('label', '', label)
            const field = node(name === 'body' ? 'textarea' : 'input')
            if(name !== 'body') field.type = type
            field.name = name
            field.maxLength = max
            field.required = name !== 'avatar'
            if(!friend && name === 'title' && nickname) field.value = nickname
            row.append(field)
            form.append(row)
        }
        let requestKey = crypto.randomUUID()
        form.addEventListener('input', () => { requestKey = crypto.randomUUID() })
        const upload = node('input')
        if(friend)
        {
            upload.type = 'file'
            upload.accept = 'image/*'
            const row = node('label', '', '或上传头像')
            row.append(upload)
            form.append(row, node('p', 'guest-hint', '申请通过后会贴上友链公告栏。'))
        }
        const submit = node('button', 'blog-primary', friend ? '提交申请' : '提交留言')
        const cancel = button('取消', () => { form.hidden = true; open.hidden = false; open.focus() })
        form.append(submit, cancel)
        section.append(open, form)
        form.addEventListener('submit', async event =>
        {
            event.preventDefault()
            if(sending) return
            sending = true
            submit.disabled = cancel.disabled = close.disabled = true
            for(const tab of nav.values()) tab.disabled = true
            status.textContent = '正在提交…'
            try
            {
                const data = Object.fromEntries(new FormData(form))
                if(friend && upload.files[0]) data.avatar = await prepareAvatar(upload.files[0])
                if(friend && !data.avatar) throw new Error('请上传头像或填写头像网址。')
                const result = await blogRequest(id, { method: 'POST', data, requestKey })
                if(!friend)
                {
                    sending = false
                    show(id, result, '留言已公开。')
                    return
                }
                requestKey = crypto.randomUUID()
                form.reset()
                form.hidden = true
                open.hidden = false
                open.focus()
                status.textContent = '友链申请已提交，等待审核。'
            }
            catch(error) { status.textContent = error instanceof TypeError ? '提交失败，请稍后重试。' : error.message }
            finally
            {
                sending = false
                submit.disabled = cancel.disabled = close.disabled = false
                for(const tab of nav.values()) tab.disabled = false
                status.scrollIntoView({ block: 'nearest' })
            }
        })
        return section
    }

    return {
        open(id, preferred)
        {
            if(sending || signal?.aborted || dialog.open) return
            releaseDriving?.()
            activeSection = null
            if(!host) dialog.showModal()
            show(id, preferred)
        }
    }
}

function renderNotice(entry, linkURL)
{
    const paper = node('article', 'notice-paper')
    const identity = node('div', 'notice-identity')
    const initial = node('span', 'notice-initial', Array.from(entry.title)[0] || '?')
    initial.setAttribute('aria-hidden', 'true')
    const avatar = avatarSource(entry.avatar)
    if(avatar)
    {
        const image = node('img', 'notice-avatar')
        image.alt = ''
        image.decoding = 'async'
        image.referrerPolicy = 'no-referrer'
        image.addEventListener('error', () => image.replaceWith(initial), { once: true })
        image.src = avatar
        identity.append(image)
    }
    else identity.append(initial)
    identity.append(node('h4', '', entry.title))
    paper.append(identity)
    if(entry.body) paper.append(node('p', 'notice-motto', entry.body))
    const href = linkURL(entry.url)
    if(href)
    {
        const link = node('a', 'notice-link', '访问博客')
        link.href = href
        link.title = href
        link.target = '_blank'
        link.rel = 'noopener noreferrer'
        paper.append(link)
    }
    return paper
}
