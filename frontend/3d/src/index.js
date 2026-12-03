import './style/main.css'
import {openGarage} from './garage/ui.js'
import { bindRaceShortcuts } from './javascript/raceOverlay.js'
import Application from './javascript/Application.js'
import { mapChatURL } from './javascript/World/MapNickname.js'

async function loadProfile()
{
    try
    {
        const response = await fetch('/api/site', { headers: { Accept: 'application/json' } })
        if(!response.ok || !response.headers.get('content-type')?.includes('application/json')) return

        const profile = await response.json()
        for(const label of document.querySelectorAll('[data-profile]'))
        {
            const value = profile[label.dataset.profile]
            if(typeof value === 'string' && value.trim()) label.textContent = value.trim()
        }
        document.title = document.querySelector('h1').textContent + ' · ' + document.querySelector('[data-profile="name"]').textContent
    }
    catch
    {
        // The rendered profile also works when the API is offline.
    }
}

loadProfile()
bindRaceShortcuts()
document.querySelector('[data-garage]').onclick=openGarage
document.querySelector('.site-chat').href = mapChatURL()

const guide = document.querySelector('.site-guide')
const wechat = document.querySelector('#wechat-id')
const copyStatus = document.querySelector('.wechat-status')
guide.addEventListener('mousewheel', event => event.stopPropagation(), { passive: true })
guide.addEventListener('keydown', event => event.stopPropagation())
guide.addEventListener('keyup', event =>
{
    // Suppress scene shortcuts such as R on guide controls.
    if(event.code === 'KeyR') event.stopPropagation()
})
document.querySelector('[data-contact="wechat"]').addEventListener('click', async () =>
{
    guide.open = true
    try
    {
        await navigator.clipboard.writeText(wechat.value)
        copyStatus.textContent = '微信号已复制'
    }
    catch
    {
        wechat.focus()
        wechat.select()
        let copied = false
        try { copied = document.execCommand('copy') } catch {}
        copyStatus.textContent = copied ? '微信号已复制' : '微信号已选中，请手动复制。'
    }
    copyStatus.scrollIntoView({ block: 'nearest' })
})

try
{
    window.application = new Application({
        $canvas: document.querySelector('.js-canvas'),
        useComposer: true
    })
}
catch(error)
{
    document.querySelector('.site-unavailable').hidden = false
    console.error('3D 场景初始化失败', error)
}
