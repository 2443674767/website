import './style.css'
import { showAIAdmin } from './ai.js'
import { commentThread } from '../javascript/World/Sections/BlogDiscussion.js'
import { blogRequest, blogNode as node, blogButton as button, blogDate, websiteUrl, avatarSource, prepareAvatar } from '../javascript/blogClient.js'

const columns = {
    posts: { label: '博客文章', add: '新建文章', fields: [
        ['title', '文章标题', 80], ['category', '分类', 24, 'text', false], ['body', '正文', 8000, 'textarea']
    ] },
    friends: { label: '友链公告', fields: [
        ['title', '用户名', 60], ['avatar', '头像网址（支持跨域读取的 HTTPS 图片）', 1000, 'url', false],
        ['body', '标语', 200, 'textarea'], ['url', '博客链接', 500, 'url']
    ] },
    guestbook: { label: '访客留言' },
    ai: { label: '聊天记录与 AI' }
}

const main = document.querySelector('#admin-content')
const editor = document.querySelector('#editor')
const logout = document.querySelector('#logout')
const requestedSection = new URLSearchParams(location.search).get('view')
const section = Object.hasOwn(columns, requestedSection) ? requestedSection : 'posts'
let pending = section !== 'guestbook'
let view = 0
let saving = false
let updateAIUser

const request = (path, options) => blogRequest('admin/' + path, options)

function feedback()
{
    const status = node('p', 'status')
    status.setAttribute('role', 'status')
    return status
}

function errorText(error)
{
    return error instanceof TypeError || error.name === 'TimeoutError' ? '连接失败，请稍后重试。' : error.message
}

function loginPage(message = '')
{
    view++
    updateAIUser = undefined
    document.title = '管理员登录 · 博客书屋管理'
    logout.hidden = true
    if(editor.open) editor.close()
    const form = node('form', 'login')
    form.append(node('h2', '', '管理员登录'))
    for(const [name, label] of [['username', '用户名'], ['password', '密码']])
    {
        const row = node('label', '', label)
        const input = node('input')
        input.name = name
        input.type = name === 'password' ? 'password' : 'text'
        input.autocomplete = name === 'password' ? 'current-password' : 'username'
        input.required = true
        row.append(input)
        form.append(row)
    }
    const signIn = node('button', 'primary', '登录')
    const status = feedback()
    status.textContent = message
    form.append(signIn, status)
    form.addEventListener('submit', async event =>
    {
        event.preventDefault()
        signIn.disabled = true
        status.textContent = ''
        try
        {
            await request('session', { method: 'POST', data: Object.fromEntries(new FormData(form)) })
            showSection()
        }
        catch(error) { status.textContent = errorText(error) }
        finally { signIn.disabled = false }
    })
    main.removeAttribute('aria-busy')
    main.replaceChildren(form)
}

function showSection(message = '')
{
    document.title = '博客书屋管理'
    logout.hidden = false
    const current = ++view
    const spec = columns[section]
    const nav = node('nav', 'main-nav')
    nav.setAttribute('aria-label', '管理栏目')
    for(const [id, column] of Object.entries(columns))
    {
        const tab = node('a', '', column.label)
        tab.href = id === 'posts' ? '/admin/' : '/admin/?view=' + id
        if(id === section) tab.setAttribute('aria-current', 'page')
        nav.append(tab)
    }

    const maps = node('a', '', '默认地图管理')
    maps.href = '/?map=default#maps'
    nav.append(maps)

    if(section === 'ai')
    {
        const panel = node('section')
        main.removeAttribute('aria-busy')
        main.replaceChildren(nav, panel)
        updateAIUser = showAIAdmin(panel, request, loginPage)
        return
    }

    const toolbar = node('div', 'toolbar')
    const filters = node('div', 'filters')
    for(const [value, label] of [[true, '待审核'], [false, '已公开']])
    {
        if(section === 'guestbook' && value) continue
        const filter = button(label, () => { pending = value; showSection() })
        filter.setAttribute('aria-pressed', String(pending === value))
        filters.append(filter)
    }
    toolbar.append(filters)
    if(spec.add) toolbar.append(button(spec.add, () => editEntry(), 'primary'))
    const status = feedback()
    status.textContent = message
    const list = node('div', 'records')
    main.removeAttribute('aria-busy')
    main.replaceChildren(nav, toolbar, status, list)
    load()

    async function load(cursor, more)
    {
        if(more) more.disabled = true
        const loading = node('p', 'muted', '正在加载…')
        list.append(loading)
        try
        {
            const query = new URLSearchParams({ pending: String(pending) })
            if(cursor) query.set('before', cursor)
            const { items, next } = await request(section + '?' + query)
            if(current !== view) return
            more?.remove()
            list.append(...items.map(renderRecord))
            if(!cursor && !items.length) list.append(node('p', 'muted', pending ? '当前没有待审核内容。' : '当前没有公开内容。'))
            if(next)
            {
                const nextPage = button('加载更多', () => load(next, nextPage))
                list.append(nextPage)
            }
        }
        catch(error)
        {
            if(current !== view) return
            if(error.status === 401) loginPage(error.message)
            else
            {
                status.textContent = errorText(error)
                if(more) more.disabled = false
                else list.append(button('重试', () => showSection()))
            }
        }
        finally { loading.remove() }
    }
}

function renderRecord(entry)
{
    const id = section
    const card = node('article', 'record')
    const title = node('h3', '', entry.title)
    const meta = node('p', 'muted', [entry.category, blogDate.format(new Date(entry.createdAt))].filter(Boolean).join(' · '))
    if(entry.pinned) title.prepend(node('span', 'pin-label', '置顶'))
    card.append(title, meta)
    if(entry.body) card.append(node('p', 'record-copy', entry.body))
    if(id === 'friends')
    {
        const source = avatarSource(entry.avatar)
        if(source)
        {
            const avatar = node('img', 'record-avatar')
            avatar.alt = ''
            avatar.referrerPolicy = 'no-referrer'
            avatar.src = source
            card.prepend(avatar)
        }
        const url = websiteUrl(entry.url)
        if(url)
        {
            const link = node('a', 'record-link', url)
            link.href = url
            link.target = '_blank'
            link.rel = 'noopener noreferrer'
            card.append(link)
        }
    }
    const actions = node('div', 'record-actions')
    const status = feedback()
    if(id === 'posts' || (id === 'friends' && !pending)) actions.append(button('编辑', () => editEntry(entry)))
    if(pending) actions.append(button(id === 'posts' ? '发布文章' : '通过审核',
        () => mutate('POST', '/approve', '已公开。'), 'primary'))
    if(!pending && (id === 'posts' || id === 'guestbook'))
    {
        const label = entry.pinned ? '取消置顶' : '置顶'
        actions.append(button(label, () => mutate('PUT', '/pin', entry.pinned ? '已取消置顶。' : '已置顶。', { pinned: !entry.pinned })))
    }
    const removal = id === 'friends' && pending ? '拒绝申请' : '删除'
    actions.append(button(removal, () =>
    {
        if(confirm(removal + '「' + entry.title + '」？')) mutate('DELETE', '', removal === '删除' ? '已删除。' : '已拒绝申请。')
    }, 'danger'))
    card.append(actions, status)
    if(!pending) card.append(commentThread(id, entry, { admin: true }))
    return card

    async function mutate(method, suffix, notice, data)
    {
        const current = view
        for(const control of actions.children) control.disabled = true
        status.textContent = ''
        try
        {
            if(suffix === '/approve') data = { revision: entry.revision }
            await request(id + '/' + entry.id + suffix, { method, data })
            if(current === view) showSection(notice)
        }
        catch(error)
        {
            if(current !== view) return
            if(error.status === 401) loginPage(error.message)
            else if(error.status === 409) showSection(error.message)
            else status.textContent = errorText(error)
        }
        finally
        {
            for(const control of actions.children) control.disabled = false
        }
    }
}

function editEntry(entry)
{
    const id = section
    const spec = columns[id]
    const form = node('form', 'edit-form')
    const title = node('h2', '', entry ? '编辑' + spec.label : spec.add)
    title.id = 'editor-title'
    form.append(title)
    for(const [name, label, max, type = 'text', required = true] of spec.fields)
    {
        const row = node('label', '', label)
        const field = node(type === 'textarea' ? 'textarea' : 'input')
        if(type !== 'textarea') field.type = type
        field.name = name
        field.maxLength = max
        field.required = required
        field.value = name === 'avatar' ? websiteUrl(entry?.avatar, true) : entry?.[name] ?? ''
        row.append(field)
        form.append(row)
    }
    const upload = node('input')
    if(id === 'friends')
    {
        upload.type = 'file'
        upload.accept = 'image/*'
        const label = node('label', '', '或上传头像')
        label.append(upload)
        form.append(label)
        if(entry?.avatar?.startsWith('data:image/jpeg;')) form.append(node('p', 'muted', '已上传头像，可上传新图片替换。'))
    }
    const actions = node('div', 'record-actions')
    const cancel = button('取消', () => editor.close())
    const submit = node('button', 'primary', entry ? '保存修改' : '保存待审核')
    const status = feedback()
    actions.append(cancel, submit)
    form.append(actions, status)
    editor.replaceChildren(form)
    editor.showModal()
    form.addEventListener('submit', async event =>
    {
        event.preventDefault()
        if(saving) return
        saving = true
        cancel.disabled = submit.disabled = true
        status.textContent = '正在保存…'
        try
        {
            const data = Object.fromEntries(new FormData(form))
            if(id === 'friends')
            {
                if(upload.files[0]) data.avatar = await prepareAvatar(upload.files[0])
                else if(!data.avatar && entry?.avatar?.startsWith('data:image/jpeg;')) data.avatar = entry.avatar
                if(!data.avatar) throw new Error('请选择一张头像，或填写 HTTPS 图片网址。')
            }
            await request(entry ? id + '/' + entry.id : id, { method: entry ? 'PUT' : 'POST', data })
            editor.close()
            if(!entry || id === 'friends') pending = true
            showSection(pending ? '已保存，待审核。' : '已保存。')
        }
        catch(error)
        {
            if(error.status === 401) loginPage(error.message)
            else status.textContent = errorText(error)
        }
        finally
        {
            saving = false
            cancel.disabled = submit.disabled = false
        }
    })
}

editor.addEventListener('cancel', event => { if(saving) event.preventDefault() })
logout.addEventListener('click', async () =>
{
    logout.disabled = true
    try
    {
        await request('session', { method: 'DELETE' })
        loginPage()
    }
    catch(error)
    {
        if(error.status === 401) loginPage()
        else showSection(errorText(error))
    }
    finally { logout.disabled = false }
})

window.addEventListener('popstate', () => updateAIUser?.())
window.addEventListener('pageshow', event => { if(event.persisted) location.reload() })
request('session').then(() => showSection()).catch(error => loginPage(error.status === 401 ? '' : errorText(error)))
