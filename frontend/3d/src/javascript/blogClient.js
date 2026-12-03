export async function blogRequest(path, { method = 'GET', data, signal, requestKey } = {})
{
    const response = await fetch('/api/blog/' + path, {
        method,
        headers: { ...(data && { 'Content-Type': 'application/json' }), ...(requestKey && { 'Idempotency-Key': requestKey }) },
        body: data ? JSON.stringify(data) : undefined,
        cache: 'no-store',
        credentials: 'same-origin',
        signal: signal ?? AbortSignal.timeout(10000)
    })
    if(response.status === 204) return
    if(response.ok) return response.json()

    const json = response.headers.get('content-type')?.includes('application/json')
    const fallback = {
        429: '操作太频繁，请稍后再试。',
        401: '请先登录后台。'
    }[response.status] ?? '书屋暂时无法连接，请稍后再试。'
    const error = new Error((json ? (await response.json()).message : '') || fallback)
    error.status = response.status
    throw error
}

export function blogNode(tag, className = '', text = '')
{
    const node = document.createElement(tag)
    node.className = className
    node.textContent = text
    return node
}

export function blogButton(label, action, className = '')
{
    const node = blogNode('button', className, label)
    node.type = 'button'
    node.addEventListener('click', action)
    return node
}

export function websiteUrl(value, httpsOnly = false)
{
    try
    {
        const url = new URL(value)
        const schemeAllowed = url.protocol === 'https:' || (!httpsOnly && url.protocol === 'http:')
        if(schemeAllowed && !url.username && !url.password) return url.href
    }
    catch {}
    return ''
}

export const blogDate = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeZone: 'Asia/Shanghai' })

const dateTimeFormat = new Intl.DateTimeFormat('zh-CN', {
    dateStyle: 'long', timeStyle: 'short', hourCycle: 'h23', timeZone: 'Asia/Shanghai'
})

export function blogDateTime(value, className = '')
{
    // Go serializes a missing time.Time from older records as year 0001.
    const date = typeof value === 'string' ? new Date(value) : null
    if(!date || !Number.isFinite(date.getTime()) || value.startsWith('0001-01-01'))
        return blogNode('span', className, '时间未记录')
    const time = blogNode('time', className, dateTimeFormat.format(date))
    time.dateTime = date.toISOString()
    time.title = '北京时间'
    return time
}

export function avatarSource(value)
{
    if(typeof value === 'string' && /^data:image\/jpeg;base64,[A-Za-z0-9+/]+={0,2}$/.test(value)) return value
    return websiteUrl(value, true)
}

export async function prepareAvatar(file)
{
    if(file.size > 8 * 1024 * 1024) throw new Error('头像原图请控制在 8 MB 内。')
    let image
    try { image = await createImageBitmap(file) }
    catch { throw new Error('这张图片无法读取，请选择其他头像。') }
    try
    {
        const canvas = document.createElement('canvas')
        canvas.width = canvas.height = 160
        const context = canvas.getContext('2d')
        const size = Math.min(image.width, image.height)
        context.fillStyle = '#f2d8a8'
        context.fillRect(0, 0, 160, 160)
        context.drawImage(image, (image.width - size) / 2, (image.height - size) / 2, size, size, 0, 0, 160, 160)
        return canvas.toDataURL('image/jpeg', .78)
    }
    finally { image.close() }
}


export const requirementChatURL = id => id ? '/chat/#development/' + id : '/chat/#development'

export const requirementStates = { pending: '待确认', queued: '已确认·待领取', started: '开发中', finished: '已实现' }

export const requirementRefreshMs = 5000

export async function requirementPage(before = 0, {state, version} = {}, limit = 6)
{
    const query = new URLSearchParams({ limit: String(limit) })
    if(before) query.set('before', String(before))
    if(state) query.set('state', state)
    if(version) query.set('version', version)
    const response = await fetch('/chat/api/requirements?' + query, {
        cache: 'no-store', credentials: 'omit', signal: AbortSignal.timeout(10000)
    })
    if(!response.ok) throw new Error('需求书架暂时无法连接。')
    const page = await response.json()
    if(!Array.isArray(page.items)) throw new Error('无法读取书架。')
    return page
}

export class RequirementCatalog
{
    constructor(read = requirementPage, preferred = null, filters = {})
    {
        this.read = read
        this.filters = filters
        this.before = 0
        this.history = []
        this.selectedID = preferred
        this.page = { items: [], next: 0 }
    }

    get selected() { return this.page.items.find(item => item.id === this.selectedID) || this.page.items[0] }

    select(id) { this.selectedID = id }

    async load()
    {
        let page = await this.read(this.before, this.filters)
        if(!this.before && this.selectedID && !page.items.some(item => item.id === this.selectedID))
        {
            // New submissions can push the open book off the first shelf between polls.
            const anchor = this.selectedID + 1
            const anchored = await this.read(anchor, this.filters)
            if(anchored.items.some(item => item.id === this.selectedID))
            {
                this.history = [0]
                this.before = anchor
                page = anchored
            }
            else this.selectedID = null
        }
        this.page = page
    }

    async older()
    {
        const before = this.page.next
        if(!before) return
        const page = await this.read(before, this.filters)
        this.history.push(this.before)
        this.before = before
        this.page = page
        this.selectedID = null
    }

    async newer()
    {
        if(!this.history.length) return
        const before = this.history.at(-1)
        const page = await this.read(before, this.filters)
        this.history.pop()
        this.before = before
        this.page = page
        this.selectedID = null
    }
}

export function groupRequirements(items, versions = [])
{
    const finished = new Map()
    const pending = []
    const active = []
    for(const item of items)
    {
        if(item.state === 'pending') pending.push(item)
        else if(item.state !== 'finished') active.push(item)
        else
        {
            const version = item.version || ''
            if(!finished.has(version)) finished.set(version, [])
            finished.get(version).push(item)
        }
    }
    const groups = []
    if(pending.length) groups.push({label: '待确认', items: pending})
    if(active.length) groups.push({label: '进行中', items: active})
    // Legacy completions without a verified release stay available under their own heading.
    const order = new Set([...versions, ...[...finished.keys()].filter(Boolean), ''])
    for(const version of order)
    {
        if(finished.has(version)) groups.push({label: version ? 'v' + version : '未记录版本', items: finished.get(version)})
    }
    return groups
}
