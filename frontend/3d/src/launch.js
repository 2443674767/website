import './style/world-launcher.css'
import { watchAccountChanges } from './build/account.js'
import { readDirectory, requestMap } from './build/map-cloud.js'
import { requestedLandmark } from './javascript/World/LandmarkArrival.js'
import flightImage from './images/sky-islands.webp'

const factory = {id:'default',name:'小站驾驶地图',sceneKind:'drive'}
const drivingImage = import.meta.env.BASE_URL + 'social/drive.png'

export function openWorldLauncher() {
    watchAccountChanges()
    window.addEventListener('pageshow', event => { if (event.persisted) location.reload() })
    const panel = document.querySelector('#world-launcher')
    const find = selector => panel.querySelector(selector)
    const loading = document.querySelector('[data-map-loading]')
    const label = loading.querySelector('[data-loading-label]')
    const status = find('[data-directory-status]')
    const start = loading.querySelector('[data-start-world]')
    const retry = find('[data-retry-world]')
    const canvas = document.querySelector('.js-canvas')
    const destination = new URL(location.href)
    const mountain = destination.searchParams.has('mountain')
    if (mountain) {
        destination.searchParams.set('map','default')
        history.replaceState(history.state,'',destination)
    }
    const explicit = destination.searchParams.get('map')
    const groundShortcut = mountain || requestedLandmark(destination) || ['#build','#requirements','#maps','#debug','#cybertruck'].includes(location.hash)
    const targetLink = explicit && (['#drive','#enter'].includes(location.hash) || performance.getEntriesByType('navigation')[0]?.type !== 'reload')
    let directory, busy = false

    function dismiss() {
        panel.hidden = true
        document.body.classList.remove('choosing-world')
    }
    document.querySelector('[data-back-world]').onclick = async event => {
        if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
        const world = window.application?.world
        if (!world?.buildMode) return
        event.preventDefault()
        // Edits already have local drafts and the visit write uses keepalive.
        // A stalled connection must still let the visitor leave the map.
        await Promise.race([
            Promise.allSettled([world.buildMode.cloud?.flush(), world.mapVisits.flush()]),
            new Promise(resolve => setTimeout(resolve, 1500))
        ])
        location.assign('/')
    }
    async function land(manualStart) {
        const {default:Application} = await import('./javascript/Application.js')
        const app = new Application({$canvas:canvas, useComposer:true, manualStart})
        window.application = app
        const screen = app.world.startingScreen
        screen.area.on('interact.launcher', () => { loading.hidden = true })
        label.hidden = true
        await screen.ready
        return {start:() => screen.area.interact(false)}
    }
    async function choose(map) {
        if (busy) return
        busy = true
        dismiss()
        loading.hidden = false
        const url = new URL(location.href)
        url.searchParams.set('map',map.id)
        if (url.hash === '#enter' || (map.sceneKind === 'flight' && url.hash === '#drive')) url.hash = ''
        history.replaceState(history.state,'',url)
        const flying = map.sceneKind === 'flight'
        try {
            if (map.id !== 'default') await requestMap('/' + map.id)
            let scene
            if (flying) {
                const {loadFlight} = await import('./flight/flight.js')
                scene = await loadFlight({canvas, map:{...map, account:directory?.account, visit:directory?.visit, legacy:directory?.legacy},
                    onLoadingScreen:() => { label.hidden = true }})
            } else {
                scene = await land(true)
            }
            start.textContent = flying ? '开始飞行' : '开始驾驶'
            start.hidden = false
            start.onclick = () => {
                start.disabled = true
                document.body.classList.toggle('flying-world',flying)
                loading.hidden = true
                scene.start()
            }
            if (document.activeElement === document.body) start.focus({preventScroll:true})
        } catch {
            label.hidden = false
            label.textContent = '地图加载失败，或已取消公开。请点击「返回选图」。'
        }
    }
    function card(map) {
        const flying = map.sceneKind === 'flight'
        const node = document.createElement('button')
        node.type = 'button'
        node.className = 'world-map-card'
        const picture = document.createElement('span')
        picture.className = 'world-map-picture' + (flying ? '' : ' drive-picture')
        const img = new Image()
        img.alt = ''
        img.src = flying ? flightImage : drivingImage
        picture.append(img)
        const meta = document.createElement('span')
        meta.className = 'world-map-meta'
        const title = document.createElement('strong')
        title.textContent = map.name
        const kind = document.createElement('small')
        kind.textContent = flying ? '无人机飞行' : '小车驾驶'
        const arrow = document.createElement('span')
        arrow.setAttribute('aria-hidden','true')
        arrow.className = 'world-arrow'
        arrow.textContent = '↗'
        meta.append(kind,title,arrow)
        node.append(picture,meta)
        node.onclick = () => choose(map)
        return node
    }
    function moreMaps(owned, published) {
        const other = find('[data-other-maps]')
        other.replaceChildren()
        if (!owned.length && !published.length) return
        const select = document.createElement('select')
        select.setAttribute('aria-label','个人与公开地图')
        for (const [title, maps] of [['我的地图',owned],['公开地图',published]]) {
            if (!maps.length) continue
            const group = document.createElement('optgroup')
            group.label = title
            for (const map of maps) group.append(new Option(map.name,map.id))
            select.append(group)
        }
        if ([...owned,...published].some(m => m.id === directory.visit?.mapId)) select.value = directory.visit.mapId
        const enter = document.createElement('button')
        enter.textContent = '加载所选地图'
        enter.onclick = () => choose([...owned,...published].find(map => map.id === select.value))
        other.append(select,enter)
    }
    async function show() {
        retry.hidden = true
        status.textContent = '正在读取可选地图…'
        try {
            directory = await readDirectory()
            const sites = [factory,...(directory.siteMaps || [])]
            const owned = directory.ownedMaps || []
            const published = directory.maps.filter(map => !owned.some(item => item.id === map.id))
            find('[data-site-maps]').replaceChildren(...sites.map(card))
            moreMaps(owned,published)
            status.textContent = ''
            if (targetLink) {
                const target = [...sites,...owned,...published].find(m => m.id === explicit)
                if (target) return choose(target)
                status.textContent = '链接中的地图已关闭，请选择其他地图。'
            }
        } catch {
            status.textContent = '暂时无法读取地图列表，请重试。'
            retry.hidden = false
        }
    }
    if (groundShortcut) {
        dismiss()
        land(false).catch(() => { document.querySelector('.site-unavailable').hidden = false })
        return
    }
    retry.onclick = show
    show()
}
