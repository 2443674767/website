import { blogNode as node, blogButton as button, websiteUrl, requirementChatURL } from '../javascript/blogClient.js'
import { createBookReader } from '../javascript/World/Sections/BlogPanel.js'
import { createRequirementLedger } from '../javascript/World/Sections/RequirementLedger.js'
import { showProjectBoards } from './readingProjects.js'
import './reading.css'

const blogTabs = [['posts','博客文章'], ['guestbook','访客留言'], ['friends','友链公告栏']]

function flightBookURL(value) {
    const href = websiteUrl(value)
    if(!href) return ''
    const url = new URL(href)
    const host = url.hostname.toLowerCase().replace(/\.$/u,'')
    const site = host === location.hostname || host === '47.113.218.74' || /(^|\.)zhangyuan\.click$/u.test(host)
    const map = /^(?:\/releases\/[^/]+)?\/+(?:index\.html)?$/iu.test(url.pathname)
    return site && map ? '' : href
}

function showContacts(host) {
    const contacts = node('section','flight-contacts')
    const links = node('nav','flight-contact-links')
    links.setAttribute('aria-label','联系方式')
    for(const [name, address, href] of [
        ['GitHub', '2443674767', 'https://github.com/2443674767/'],
        ['CSDN 博客', 'qq_52640808', 'https://blog.csdn.net/qq_52640808?spm=1000.2115.3001.10640'],
        ['163 邮箱', 'yuan_zhang_daxia@163.com', 'mailto:yuan_zhang_daxia@163.com']
    ]) {
        const link = node('a','flight-contact')
        link.href = href
        if(!href.startsWith('mailto:')) {
            link.target = '_blank'
            link.rel = 'noopener noreferrer'
        }
        link.append(node('strong','',name), node('span','',address))
        links.append(link)
    }
    const row = node('div','flight-wechat')
    const label = node('label','','微信号')
    const field = node('input')
    field.readOnly = true
    field.value = 'yuan_zhang_daxia'
    label.append(field)
    const status = node('p','flight-reading-status')
    status.setAttribute('role','status')
    const copy = button('复制微信号', async () => {
        try {
            await navigator.clipboard.writeText(field.value)
            status.textContent = '微信号已复制。'
        } catch {
            field.focus()
            field.select()
            let copied = false
            try { copied = document.execCommand('copy') } catch {}
            status.textContent = copied ? '微信号已复制。' : '微信号已选中，请手动复制。'
        }
    })
    row.append(label, copy)
    contacts.append(links, row, status)
    host.append(contacts)
}

function showRequirements(host, {signal, openFrame}) {
    const shelf = node('div','blog flight-ledger')
    host.append(shelf)
    const flightChat = id => requirementChatURL(id).replace('/chat/', '/chat/flight/')
    const ledger = createRequirementLedger(shelf, null, null, flightChat)
    shelf.addEventListener('click', event => {
        const link = event.target.closest('a')
        if(!link) return
        event.preventDefault()
        openFrame(link.pathname + link.hash, '需求讨论')
    })
    signal.addEventListener('abort', () => ledger.close(), {once:true})
}

export function mountReading(id, host, context) {
    if(context.signal.aborted) return
    const body = node('div','flight-reading')
    host.append(body)
    switch(id) {
        case 'blog':
            createBookReader(blogTabs, {host:body, signal:context.signal, nickname:context.nickname, linkURL:flightBookURL}).open('posts')
            break
        case 'requirements': showRequirements(body, context); break
        case 'information': showContacts(body); break
        case 'projects': showProjectBoards(body, context); break
    }
}
