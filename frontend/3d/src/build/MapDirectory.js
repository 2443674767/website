import { accountControls } from './account.js'
import { blogRequest } from '../javascript/blogClient.js'
import { CloudLayout, getDraftStorage, legacyItems, readDirectory, requestMap } from './map-cloud.js'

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
            <div class="build-content"><section data-account></section><button hidden type="button" data-claim>将此浏览器的旧建造归入当前账号</button><label for="map-destination">可驾驶的地图</label>
            <div class="build-row"><select id="map-destination"></select><button type="button" data-go>进入地图</button></div>
            <form data-owner hidden><label for="map-name">我的地图名称</label><div class="build-row">
            <input id="map-name" required maxlength="48"><button type="submit">保存名称</button></div>
            <button type="button" data-publish></button><small data-visibility></small></form>
            <section hidden data-steward><button type="button" data-copy>设为全站默认地图</button>
            <div hidden data-confirm><p data-copy-summary></p><div class="build-row"><button type="button" data-apply>确认替换</button><button type="button" data-cancel>取消</button></div></div></section>
            <form hidden data-site-copy><label for="site-map-name">保存为新的站长地图</label>
            <div class="build-row"><input id="site-map-name" required maxlength="48" placeholder="新地图名称"><button type="submit">添加到选图页</button></div>
            <small>保存当前布局的副本，所有访客均可选择。</small></form>
            <p data-message role="status"></p></div>`
        document.querySelector('main').append(this.panel)
        const get = selector => this.panel.querySelector(selector)
        this.setAccount = accountControls(get('[data-account]'))
        this.claim = get('[data-claim]')
        this.claim.onclick = () => this.claimLegacy()
        this.steward = get('[data-steward]')
        this.copy = get('[data-copy]')
        this.confirm = get('[data-confirm]')
        this.copy.onclick = () => this.run(async () => {
            const current = await requestMap('/default')
            this.copyRevision = current.revision
            get('[data-copy-summary]').textContent = '将「' + this.selectedMap().name + '」当前布局复制为默认地图，替换现有默认布局。原作者可继续编辑自己的地图。'
            this.confirm.hidden = false
            this.copy.hidden = true
        })
        get('[data-cancel]').onclick = () => this.showOwner()
        get('[data-apply]').onclick = () => this.run(async () => {
            await blogRequest('admin/ai/default-map/copy', {method:'POST',data:{mapId:this.select.value, revision:this.copyRevision}})
            await this.mode.navigate('default')
        })
        this.siteForm = get('[data-site-copy]')
        this.siteName = get('#site-map-name')
        this.siteForm.onsubmit = event => {
            event.preventDefault()
            this.run(async () => {
                const name = this.siteName.value.trim()
                if (!name) return
                if (this.mode.cloud && !await this.mode.cloud.flush()) throw new Error('请先完成布局同步。')
                const signature = JSON.stringify([this.select.value,name])
                if (this.lastPublish?.signature !== signature)
                    this.lastPublish = {signature,id:crypto.randomUUID().replaceAll('-','')}
                const copy = await blogRequest('admin/ai/default-map/publish', {method:'POST',data:{id:this.lastPublish.id,mapId:this.select.value,name}})
                this.render(await readDirectory())
                this.select.value = copy.id
                this.showOwner()
                this.siteName.value = ''
                this.status.textContent = '「' + copy.name + '」已添加到首页，访客可以选用。'
            })
        }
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
            else await this.mode.navigate(id, false, true)
        })
        this.owner.onsubmit = event => {
            event.preventDefault()
            const name = this.name.value.trim()
            if (name) this.update({name})
        }
        this.publish.onclick = () => this.update({public:!this.selectedMap().public})
    }
    async readAdmin() {
        try { await blogRequest('admin/session'); this.admin = true }
        catch { this.admin = false }
        return this.admin
    }
    defaultLayout(storage, notify, map) {
        const request = async (path, method, data) => {
            if (method === 'PUT') return blogRequest('admin/ai/default-map/layout', {method, data})
            return {...await requestMap('/default'), owned:true}
        }
        return new CloudLayout('default', storage, notify, request, map.generation)
    }
    hasLocalLegacy() {
        try { return legacyItems(getDraftStorage()).length > 0 } catch { return false }
    }
    claimLegacy() {
        return this.run(async () => {
            let id = this.data.legacy ? (await requestMap('/claim', 'POST')).mapId : ''
            if (this.hasLocalLegacy()) {
                id ||= this.data.mine?.id || (await requestMap('/mine', 'POST')).id
                const cloud = new CloudLayout(id, getDraftStorage(), () => {})
                cloud.importLegacy()
                await cloud.flush()
            }
            const directory = await readDirectory()
            if (this.data.legacy?.visit && !this.data.visit && directory.visit) {
                return this.mode.navigate(directory.visit.mapId)
            }
            if (id) return this.mode.navigate(id)
            this.render(directory)
            this.status.textContent = '旧建造已归入当前账号。'
        })
    }
    selectedMap() {
        return this.maps.find(map => map.id === this.select.value)
    }
    async open() {
        this.mode.world.controls.releaseActions()
        if (!this.panel.open) this.panel.showModal()
        this.status.textContent = '正在读取地图…'
        await this.run(async () => {
            const [directory] = await Promise.all([readDirectory(), this.readAdmin()])
            this.render(directory)
            this.status.textContent = this.mode.entryMessage || ''
        })
    }
    render(data) {
        this.data = data
        const owned = data.ownedMaps || (data.mine ? [data.mine] : [])
        this.maps = [...(data.siteMaps || []), ...owned, ...data.maps.filter(map => !owned.some(item => item.id === map.id))]
        this.setAccount(data.account)
        this.claim.hidden = !data.account || (!data.legacy && !this.hasLocalLegacy())
        const options = [new Option('默认地图', 'default')]
        for (const map of owned) options.push(new Option('我的地图 · ' + map.name, map.id))
        if (data.account && !owned.length) options.push(new Option('创建我的地图', 'mine'))
        const sites = document.createElement('optgroup')
        sites.label = '站长地图'
        for (const map of data.siteMaps || []) sites.append(new Option(map.name,map.id))
        if (sites.children.length) options.push(sites)
        const publicMaps = document.createElement('optgroup')
        publicMaps.label = '公开地图'
        for (const map of this.maps) if (!map.siteMap && !map.owned && map.id !== 'default') publicMaps.append(new Option(map.name, map.id))
        this.select.replaceChildren(...options)
        if (publicMaps.children.length) this.select.append(publicMaps)
        this.select.value = this.mode.mapId || this.mode.pendingMapId || 'default'
        this.showOwner()
    }
    showOwner() {
        const mine = this.selectedMap()
        this.confirm.hidden = true
        this.copy.hidden = false
        this.steward.hidden = !this.admin || !mine?.public || mine.sceneKind === 'flight'
        this.siteForm.hidden = !this.admin || (this.select.value !== 'default' && (!mine?.public || mine.sceneKind === 'flight'))
        this.owner.hidden = !mine?.owned
        if (this.owner.hidden) return
        this.name.value = mine.name
        this.publish.textContent = mine.public ? '取消公开' : '公开我的地图'
        this.visibility.textContent = mine.public ? '已公开，访客可以进入并驾驶。' : '仅自己可见。公开后，访客可以进入并驾驶。'
    }
    update(patch) {
        return this.run(async () => {
            if (patch.public) {
                const cloud = this.mode.mapId === this.select.value && this.mode.cloud || new CloudLayout(this.select.value, getDraftStorage(), () => {})
                if (!await cloud.flush()) {
                    this.status.textContent = '请在建造模式中完成布局同步后，再公开地图。'
                    return
                }
            }
            const mine = await requestMap('/' + this.select.value, 'PATCH', patch)
            if (mine.id === this.mode.mapId) this.button.textContent = '地图 · ' + mine.name
            this.render(await readDirectory())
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
            this.status.textContent = ({400:'请检查地图设置后再试。',401:'请先登录相应账号，再打开地图选择。',
                403:'当前账号无权执行此操作。',404:'这张地图已关闭或不存在。',
                409:'地图名称已被使用，或布局已经更新，请核对后重试。'})[error.status] || '暂时无法读取或更新地图，请重试。'
            this.confirm.hidden = true
            this.copy.hidden = false
        } finally {
            this.busy = false
            for (const element of controls) element.disabled = false
            this.go.disabled = !this.select.value
        }
    }
}
