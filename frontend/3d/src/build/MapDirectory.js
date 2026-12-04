import { CloudLayout, readDirectory, requestMap } from './map-cloud.js'

export class MapDirectory {
    constructor(mode) {
        this.mode = mode
        this.button = document.createElement('button')
        this.button.type = 'button'
        this.button.className = 'site-arcade build-open'
        this.button.textContent = '地图'
        this.button.setAttribute('aria-haspopup', 'dialog')
        this.button.onclick = () => this.open()
        document.querySelector('.map-shortcuts').prepend(this.button)
        this.panel = document.createElement('dialog')
        this.panel.className = 'map-directory map-build-panel'
        this.panel.setAttribute('aria-labelledby', 'map-directory-title')
        this.panel.innerHTML = `<header><h2 id="map-directory-title">选择地图</h2><button type="button" data-close>关闭</button></header>
            <div class="build-content"><label for="map-destination">可驾驶的地图</label>
            <div class="build-row"><select id="map-destination"></select><button type="button" data-go>进入地图</button></div>
            <form data-owner hidden><label for="map-name">我的地图名称</label><div class="build-row">
            <input id="map-name" required maxlength="48"><button type="submit">保存名称</button></div>
            <button type="button" data-publish></button><small data-visibility></small></form>
            <p data-message role="status"></p></div>`
        document.querySelector('main').append(this.panel)
        const get = selector => this.panel.querySelector(selector)
        this.select = get('select')
        this.owner = get('[data-owner]')
        this.name = get('#map-name')
        this.publish = get('[data-publish]')
        this.visibility = get('[data-visibility]')
        this.go = get('[data-go]')
        this.status = get('[data-message]')
        get('[data-close]').onclick = () => this.panel.close()
        for (const kind of ['keydown','keyup','mousedown','wheel','touchstart','touchmove'])
            this.panel.addEventListener(kind, event => event.stopPropagation())
        this.select.onchange = () => this.showOwner()
        this.go.onclick = () => this.run(async () => {
            let id = this.select.value
            if (id === 'mine') id = (await requestMap('/mine', 'POST')).id
            if (id === (this.mode.mapId || this.mode.pendingMapId)) this.panel.close()
            else await this.mode.navigate(id)
        })
        this.owner.onsubmit = event => {
            event.preventDefault()
            const name = this.name.value.trim()
            if (name) this.update({name})
        }
        this.publish.onclick = () => this.update({public:!this.data.mine.public})
    }
    async open() {
        this.mode.world.controls.releaseActions()
        if (!this.panel.open) this.panel.showModal()
        this.status.textContent = '正在读取地图…'
        await this.run(async () => {
            this.render(await readDirectory())
            this.status.textContent = this.mode.entryMessage || ''
        })
    }
    render(data) {
        this.data = data
        const mine = data.mine
        const options = [new Option('默认地图', 'default'), new Option(mine ? '我的地图 · ' + mine.name : '创建我的地图', mine?.id || 'mine')]
        const publicMaps = document.createElement('optgroup')
        publicMaps.label = '公开地图'
        for (const map of data.maps) if (map.id !== mine?.id && map.id !== 'default') publicMaps.append(new Option(map.name, map.id))
        this.select.replaceChildren(...options)
        if (publicMaps.children.length) this.select.append(publicMaps)
        this.select.value = this.mode.mapId || this.mode.pendingMapId || 'default'
        this.showOwner()
    }
    showOwner() {
        const mine = this.data.mine
        this.owner.hidden = !mine || this.select.value !== mine.id
        if (this.owner.hidden) return
        this.name.value = mine.name
        this.publish.textContent = mine.public ? '取消公开' : '公开我的地图'
        this.visibility.textContent = mine.public ? '已公开，访客可以进入并驾驶。' : '仅自己可见。公开后，访客可以进入并驾驶。'
    }
    update(patch) {
        return this.run(async () => {
            if (patch.public) {
                const cloud = this.mode.cloud || new CloudLayout(this.data.mine.id, window.localStorage, () => {})
                if (!await cloud.flush()) {
                    this.status.textContent = '请在建造模式中完成布局同步后，再公开地图。'
                    return
                }
            }
            const mine = await requestMap('/' + this.data.mine.id, 'PATCH', patch)
            if (mine.id === this.mode.mapId) this.button.textContent = '地图 · ' + mine.name
            this.render({...this.data, mine})
            this.select.value = mine.id
            this.showOwner()
            this.status.textContent = '地图设置已保存。'
        })
    }
    async run(action) {
        if (this.busy) return
        this.busy = true
        const controls = [...this.panel.querySelectorAll('select, input, button:not([data-close])')]
        for (const element of controls) element.disabled = true
        try { await action() }
        catch (error) {
            this.status.textContent = error.status === 400 ? '请检查地图名称，再保存一次。' : '无法读取或更新地图，请重新打开地图选择。'
        } finally {
            this.busy = false
            for (const element of controls) element.disabled = false
            this.go.disabled = !this.select.value
        }
    }
}
