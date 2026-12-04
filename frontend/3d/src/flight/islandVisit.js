const platforms = {
    intro:'guide', crossroads:'atlas', blog:'reading', requirements:'reading', projects:'reading',
    information:'reading', arcade:'activity', chat:'activity', mountain:'activity',
    playground:'activity', wigs:'activity', konami:'activity'
}
export const islandPanelType = id => Object.hasOwn(platforms,id) ? platforms[id] : undefined

function mountSquare(id, host, context) {
    if(id === 'intro') {
        host.innerHTML = `<article class="flight-guide"><h3>飞行手册</h3>
            <dl><dt>前进与转向</dt><dd>用 W、S 前进或后退，A、D 转向。触屏拖动左摇杆。</dd>
            <dt>升降与悬停</dt><dd>空格上升，Shift 下降。触屏按住右侧升降按钮，松开即可悬停。</dd>
            <dt>切换视角</dt><dd>按 V 或点仪表旁的视角按钮，在跟随、第一人称和俯视间切换。</dd>
            <dt>探访空岛</dt><dd>在右上角选择目的地，按方位和高度靠近岛前，再点「进入」。</dd></dl>
            <button type="button">返回起飞点</button></article>`
        host.querySelector('button').onclick = () => { context.reset(); context.close() }
        return
    }
    const heading = document.createElement('h3')
    heading.textContent = '群岛航线'
    const list = document.createElement('div')
    list.className = 'flight-atlas'
    for(const {label, id:target, position} of context.destinations) {
        if(target === id) continue
        const button = document.createElement('button')
        const distance = document.createElement('small')
        distance.textContent = Math.round(position.distanceTo(context.motion.position)) + ' m'
        button.append(label, distance)
        button.setAttribute('aria-label', '导航至' + label)
        button.onclick = () => { context.navigate(target); context.close() }
        list.append(button)
    }
    host.replaceChildren(heading, list)
}

export function createIslandVisit(root, options) {
    const dialog = document.createElement('dialog')
    dialog.className = 'flight-visit'
    dialog.setAttribute('aria-labelledby','flight-visit-title')
    dialog.innerHTML = `<header class="flight-visit-header"><h2 id="flight-visit-title"></h2>
        <button type="button" data-resume autofocus>继续飞行</button></header>
        <div class="flight-visit-content"></div><div class="flight-visit-frame" hidden></div>`
    root.append(dialog)
    const title = dialog.querySelector('h2')
    const content = dialog.querySelector('.flight-visit-content')
    const viewer = dialog.querySelector('.flight-visit-frame')
    let session, frame
    function endSession() {
        session?.abort()
        session = null
        frame = null
        viewer.replaceChildren()
        viewer.hidden = true
        content.replaceChildren()
        content.hidden = false
    }
    function close() {
        endSession()
        if(dialog.open) dialog.close()
        root.focus({preventScroll:true})
    }
    dialog.querySelector('[data-resume]').onclick = close
    dialog.addEventListener('cancel', event => { event.preventDefault(); close() })

    function open(destination) {
        endSession()
        session = new AbortController()
        const {signal} = session
        title.textContent = destination.label
        dialog.dataset.island = destination.id
        if(!dialog.open) dialog.showModal()
        const kind = islandPanelType(destination.id)
        function openFrame(address, caption) {
            if(signal.aborted) return
            const url = new URL(address, location.href)
            if(url.origin !== location.origin || !/^\/(games\/|race\/|chat\/flight\/|work\/(2025|2026)work\.html)$/.test(url.pathname))
                throw new Error('未知的空岛展览地址')
            viewer.replaceChildren()
            if(kind === 'reading') {
                const back = document.createElement('button')
                back.type = 'button'
                back.textContent = '返回' + destination.label
                back.onclick = () => {
                    frame = null
                    viewer.replaceChildren()
                    viewer.hidden = true
                    content.hidden = false
                    content.querySelector('button,a')?.focus()
                }
                viewer.append(back)
            }
            frame = document.createElement('iframe')
            frame.title = caption || destination.label
            frame.sandbox = 'allow-scripts allow-same-origin allow-forms allow-downloads allow-popups'
            frame.allow = url.pathname === '/chat/flight/' ? 'microphone; camera; clipboard-write' : 'fullscreen; gamepad; clipboard-write'
            frame.src = url.href
            if(url.pathname.startsWith('/work/')) {
                frame.addEventListener('load', () => {
                    const doc = frame?.contentDocument
                    if(!doc) return
                    for(const link of doc.links) {
                        const target = new URL(link.href)
                        const site = target.origin === url.origin || ['https://zhangyuan.click','https://www.zhangyuan.click'].includes(target.origin)
                        if(site && target.pathname === '/') {
                            link.textContent = '返回项目画板'
                            link.removeAttribute('target')
                            link.href = '#'
                            link.onclick = event => { event.preventDefault(); viewer.querySelector('button')?.click() }
                        }
                    }
                }, {signal})
            }
            viewer.append(frame)
            content.hidden = true
            viewer.hidden = false
            return frame
        }
        window.addEventListener('message', event => {
            if(!frame || event.origin !== location.origin || event.source !== frame.contentWindow) return
            if(event.data === 'return-to-world') close()
            if(event.data === 'flight-requirements' && frame.contentWindow.location.pathname === '/chat/flight/') {
                const shelf = options.destinations.find(item => item.id === 'requirements')
                if(shelf) open(shelf)
            }
        }, {signal})
        const context = {...options, openFrame, signal, close}
        async function mount() {
            const host = document.createElement('section')
            content.replaceChildren(host)
            host.textContent = '正在打开…'
            try {
                let build = mountSquare
                if(kind === 'activity') build = (await import('./activities.js')).mountActivity
                if(kind === 'reading') build = (await import('./reading.js')).mountReading
                if(signal.aborted) return
                host.replaceChildren()
                await build(destination.id, host, context)
            } catch {
                if(signal.aborted) return
                const retry = document.createElement('button')
                retry.type = 'button'
                retry.textContent = '重新打开'
                retry.onclick = () => open(destination)
                host.replaceChildren('暂时无法打开展区。', retry)
            }
        }
        mount()
    }
    return {dialog, open, dispose() { endSession(); dialog.remove() }}
}
