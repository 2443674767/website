import { mapProjection, places } from './MapLayout.js'

const palette = {
    field: '#e4edf1', grid: '#cfdae2', park: '#badbc7', parkEdge: '#8eb69d',
    plaza: '#d7dee9', plazaEdge: '#a9b8ca', court: '#c8d3e2', courtEdge: '#a2b1c4',
    road: '#ffffff', roadEdge: '#a9b8c8', ink: '#34475e', visitors: '#1767b8'
}

// Center colors of the matcap textures used for the eight vehicle finishes.
const bodyColors = {
    beige: '#f1d6c4', blue: '#848ac4', emeraldGreen: '#88c6b3', green: '#e9e97c',
    orange: '#eeac63', purple: '#bc84bf', red: '#ee785f', yellow: '#f2e788'
}

function paintMap(canvas, map, world, expanded, markers, selected)
{
    const ctx = canvas.getContext('2d')
    const { clientWidth: width, clientHeight: height } = canvas
    const ratio = Math.min(window.devicePixelRatio || 1, 2)
    if(canvas.width !== Math.round(width * ratio) || canvas.height !== Math.round(height * ratio))
    {
        canvas.width = Math.round(width * ratio)
        canvas.height = Math.round(height * ratio)
    }
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
    ctx.fillStyle = palette.field
    ctx.fillRect(0, 0, width, height)
    // Keep the grid aligned with world coordinates as the map scales for outlying cars.
    let step = map.scale * 10
    while(step < 11) step *= 2
    ctx.beginPath()
    for(let x = map.x(0) % step; x <= width; x += step) { ctx.moveTo(x, 0); ctx.lineTo(x, height) }
    for(let y = map.y(0) % step; y <= height; y += step) { ctx.moveTo(0, y); ctx.lineTo(width, y) }
    ctx.lineWidth = .65
    ctx.strokeStyle = palette.grid
    ctx.stroke()

    function path(points)
    {
        ctx.beginPath()
        points.forEach(([x, y], i) => i === 0 ? ctx.moveTo(map.x(x), map.y(y)) : ctx.lineTo(map.x(x), map.y(y)))
    }
    function district(points, fill, edge)
    {
        path(points)
        ctx.closePath()
        ctx.fillStyle = fill
        ctx.fill()
        ctx.strokeStyle = edge
        ctx.lineWidth = expanded ? 1.1 : .6
        ctx.stroke()
    }
    function route(points)
    {
        path(points)
        const w = Math.max(expanded ? 2 : 1.1, map.scale * 2.8)
        ctx.lineWidth = w + (expanded ? 2 : 1.2)
        ctx.strokeStyle = palette.roadEdge
        ctx.stroke()
        ctx.lineWidth = w
        ctx.strokeStyle = palette.road
        ctx.stroke()
    }

    function block(x, y, w, h, color)
    {
        ctx.fillStyle = color
        ctx.fillRect(map.x(x - w / 2), map.y(y + h / 2), w * map.scale, h * map.scale)
    }

    ctx.lineJoin = 'round'
    ctx.lineCap = 'round'
    district([[-54,-14],[-31,-14],[-21,-20],[-21,-45],[-49,-45],[-54,-40]], palette.park, palette.parkEdge)
    block(-38,-30,24,7.2,'#dce4bc')
    block(-38,-26.4,24,.8,palette.parkEdge)
    block(-38,-33.6,24,.8,palette.parkEdge)
    for(const x of [-29,-34,-39]) block(x,-20,1.1,5.3,'#8da180')
    const court = places.information
    district([[-11.2,11],[24.8,11],[24.8,-8],[-11.2,-8]].map(([x,y]) => [x+court.x,y+court.y]), palette.court, palette.courtEdge)
    district([[-14,6],[10,6],[12,1],[10,-7],[-12,-7]], palette.plaza, palette.plazaEdge)
    const bookshop = places.blog
    district([[-12,5],[11,5],[11,-4],[-12,-4]].map(([x,y]) => [x+bookshop.x,y+bookshop.y]), palette.park, palette.parkEdge)
    const shelf = world.sections.requirements?.container
    if(shelf)
    {
        ctx.save()
        ctx.translate(map.x(shelf.position.x), map.y(shelf.position.y))
        ctx.rotate(-shelf.rotation.z)
        const unit = map.scale * shelf.scale.x
        ctx.fillStyle = '#a68c57'
        ctx.fillRect(-4.2 * unit, -.55 * unit, 8.4 * unit, 1.1 * unit)
        ctx.restore()
    }
    block(places.arcade.x,places.arcade.y,2.8,1.7,'#324fc1')
    block(places.chat.x,places.chat.y,2.9,2.7,'#508784')
    block(bookshop.x-3.55,bookshop.y+1.34,14.2,4.5,'#85aa87')
    block(bookshop.x+8.55,bookshop.y-.48,6.84,1.1,'#85aa87')
    const boards = world.sections.projects?.items ?? [places.projects, { x: 54, y: -30 }, { x: 78, y: -30 }]
    for(const { x, y } of boards)
    {
        district([[x-8,y+6],[x+8,y+6],[x+8,y-4],[x-8,y-4]], palette.plaza, palette.plazaEdge)
    }
    route([[0,0],[0,-69.5]])
    route([[-24,-30],[0,-30], ...boards.map(({ x, y }) => [x, y])])
    route([[0,-8],[8,-12],[15,-13.5],[29,-13.5],[38,-13.5]])

    // Gatehouses, exhibition stands and board silhouettes make the roads recognizable at a glance.
    for(const dy of [9.9, -6.7]) block(court.x-1.2,court.y+dy,7.6,2.05,'#8a6f5a')
    for(let i = 0; i < 10; i++) block(court.x + 1.95 + i * 2.4, court.y, 1.5, 2.3, '#ae937e')
    const boardOffsets = [[-5], [-5,0,5], [-8.55,-2.85,2.85,8.55]]
    boards.forEach(({x,y}, i) =>
    {
        const actual = world.sections.projects?.items[i]?.boards?.items
        if(actual) for(const board of actual) block(board.x,board.y,4,.95,'#a68c57')
        else for(const dx of boardOffsets[i] ?? []) block(x + dx,y + 5,4,.95,'#a68c57')
    })

    const labels = []
    const labelSize = expanded ? 12 : 9
    ctx.font = (expanded ? '600 ' : '550 ') + labelSize + 'px system-ui, sans-serif'
    ctx.textBaseline = 'middle'
    function landmark(place, text, offsets)
    {
        const x = map.x(place.x), y = map.y(place.y)
        if(x < 3 || x > width - 3 || y < 3 || y > height - 3) return
        const radius = expanded ? 2.7 : 1.7
        ctx.beginPath()
        ctx.arc(x, y, radius, 0, Math.PI * 2)
        ctx.fillStyle = palette.ink
        ctx.fill()
        if(!text) return
        const w = ctx.measureText(text).width
        const candidates = expanded ? [...offsets, [0,-24], [0,24], [-38,-16], [36,-22], [38,20], [-40,24]] : offsets
        for(const [dx, dy] of candidates)
        {
            const tx = Math.max(w / 2 + 3, Math.min(width - w / 2 - 3, x + dx))
            const ty = Math.max(labelSize / 2 + 2, Math.min(height - labelSize / 2 - 2, y + dy))
            const box = [tx - w / 2 - 2, tx + w / 2 + 2, ty - labelSize / 2 - 2, ty + labelSize / 2 + 2]
            if(labels.some(([l,r,t,b]) => l < box[1] && r > box[0] && t < box[3] && b > box[2])) continue
            labels.push(box)
            if(expanded && Math.hypot(dx, dy) > 30)
            {
                ctx.strokeStyle = '#9baebe'
                ctx.lineWidth = .8
                ctx.beginPath()
                ctx.moveTo(x, y)
                ctx.lineTo(tx, ty)
                ctx.stroke()
            }
            ctx.textAlign = 'center'
            ctx.lineWidth = expanded ? 3.5 : 2.5
            ctx.strokeStyle = palette.field
            ctx.strokeText(text, tx, ty)
            ctx.fillStyle = palette.ink
            ctx.fillText(text, tx, ty)
            break
        }
    }
    const above = [[0,-10],[0,11]]
    const below = [[0,11],[0,-10]]
    landmark(places.intro, expanded ? places.intro.label : '起点', expanded ? [[-24,-13],[-30,0]] : [[-13,-8],[-15,2]])
    landmark(places.requirements, expanded ? places.requirements.label : '书架', [[15,-12],[12,10],[31,-20]])
    landmark(places.chat, expanded && places.chat.label, [[20,13],[18,-15]])
    landmark(places.blog, expanded ? places.blog.label : '', [[22,-3],[10,12],[0,-12]])
    landmark(places.playground, expanded ? places.playground.label : '球场', below)
    landmark(places.information, expanded ? places.information.label : '长城', below)
    landmark(boards[Math.floor(boards.length / 2)], places.projects.label, below)
    landmark(places.crossroads, expanded && places.crossroads.label, [[-28,-12],[-25,12],[0,10]])
    landmark(places.arcade, expanded ? places.arcade.label : '', [[-28,-13],[-32,0]])
    landmark(places.mountain, expanded && places.mountain.label, above)
    landmark(places.wigs, expanded && places.wigs.label, below)
    landmark(places.konami, expanded && places.konami.label, above)

    const radius = expanded ? 4.5 : 3.2
    ctx.lineWidth = expanded ? 1.5 : 1
    ctx.strokeStyle = '#3c5146'
    function dot(car)
    {
        ctx.beginPath()
        ctx.arc(car.x, car.y, radius, 0, Math.PI * 2)
        ctx.fillStyle = bodyColors[car.body] ?? palette.visitors
        ctx.fill()
        ctx.stroke()
    }
    markers.forEach(dot)
    if(selected)
    {
        dot(selected)
        ctx.beginPath()
        ctx.arc(selected.x, selected.y, radius + 2, 0, Math.PI * 2)
        ctx.strokeStyle = '#263b56'
        ctx.lineWidth = 1.25
        ctx.stroke()
    }
}

export default class MapOverview
{
    constructor(world, openMountainRace)
    {
        this.world = world
        this.players = []
        this.dirty = true
        this.lastTick = -Infinity
        this.button = document.createElement('button')
        this.button.type = 'button'
        this.button.className = 'map-overview'
        this.button.setAttribute('aria-label', '展开地图全览')
        this.button.setAttribute('aria-haspopup', 'dialog')
        this.button.setAttribute('aria-controls', 'map-overview-dialog')
        this.button.setAttribute('aria-expanded', 'false')
        this.button.innerHTML = '<span class="map-overview-caption"><strong>地图全览</strong><span class="map-overview-online" id="mini-map-online"></span><span class="map-overview-expand" aria-hidden="true"></span></span>'
        this.button.setAttribute('aria-describedby', 'mini-map-online')
        this.small = this.makeView(this.button)
        const header = document.querySelector('.site-header')
        header.insertBefore(this.button, header.querySelector('.site-guide'))

        this.dialog = document.createElement('dialog')
        this.dialog.id = 'map-overview-dialog'
        this.dialog.className = 'map-overview-dialog'
        this.dialog.setAttribute('aria-labelledby', 'map-overview-title')
        this.dialog.setAttribute('aria-description', '点击车标，或按左右方向键查看游客名')
        this.dialog.innerHTML = '<header><h2 id="map-overview-title">地图全览</h2><span class="map-overview-online"></span><button type="button" aria-label="关闭地图全览" autofocus>×</button></header>'
        this.large = this.makeView(this.dialog)
        this.countLabels = [this.button, this.dialog].map(node => node.querySelector('.map-overview-online'))
        this.setOnline(null)
        this.dialog.insertAdjacentHTML('beforeend', '<footer><a data-trail href="/?mountain=1">山地越野</a><span class="map-overview-self-key">我的小车</span><span class="map-overview-peer-key">点击车标查看游客名</span></footer>')
        this.enterMountain = () =>
        {
            this.dialog.close()
            openMountainRace()
        }
        this.dialog.querySelector('[data-trail]').onclick = event =>
        {
            event.preventDefault()
            this.enterMountain()
        }
        this.dialog.setAttribute('aria-keyshortcuts', 'ArrowLeft ArrowRight')
        this.dialog.addEventListener('keydown', event =>
        {
            event.stopPropagation()
            const direction = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
            if(!direction) return
            const cars = this.large.self ? [this.large.self, ...this.players] : this.players
            if(!cars.length) return
            event.preventDefault()
            const index = cars.findIndex(car => car.id === this.selectedId)
            const start = index < 0 && direction < 0 ? 0 : index
            this.select(cars[(start + direction + cars.length) % cars.length].id)
        })
        this.dialog.addEventListener('keyup', event => event.stopPropagation())
        for(const panel of [this.button, this.dialog])
            panel.addEventListener('mousedown', event => event.stopPropagation())
        this.dialog.querySelector('button').addEventListener('click', () => this.dialog.close())
        this.dialog.addEventListener('click', event =>
        {
            if(event.target === this.dialog) this.dialog.close()
        })
        this.dialog.addEventListener('close', () =>
        {
            this.button.setAttribute('aria-expanded', 'false')
            this.dirty = true
            this.draw()
        })
        this.button.addEventListener('click', event =>
        {
            if(event.detail && this.pick(this.small, event)) return
            world.controls.releaseActions()
            this.dialog.showModal()
            this.button.setAttribute('aria-expanded', 'true')
            this.dirty = true
            this.draw()
        })
        this.large.canvas.addEventListener('click', event =>
        {
            if(!this.pick(this.large, event)) this.select(null)
        })
        document.body.append(this.dialog)
        const observer = new ResizeObserver(() => { this.dirty = true; this.draw() })
        observer.observe(this.small.canvas)
        observer.observe(this.large.canvas)
        world.time.on('tick', () =>
        {
            if(document.hidden || world.time.elapsed - this.lastTick < 100) return
            this.lastTick = world.time.elapsed
            this.draw()
        })
    }

    makeView(parent)
    {
        const viewport = document.createElement('span')
        viewport.className = 'map-overview-field'
        viewport.innerHTML = '<canvas aria-label="当前地图、地标和在线小车"></canvas><span class="map-overview-arrow" aria-hidden="true"></span><span class="map-overview-north" aria-hidden="true">北</span><span class="map-overview-name" role="status" hidden></span>'
        parent.append(viewport)
        return { canvas: viewport.querySelector('canvas'), arrow: viewport.querySelector('.map-overview-arrow'), label: viewport.querySelector('.map-overview-name') }
    }

    setOnline(count)
    {
        if(this.online === count) return
        this.online = count
        for(const label of this.countLabels) label.textContent = count == null ? '在线 —' : `在线 ${count} 人`
        if(count == null && this.selectedId) this.select(null)
    }

    updatePlayers(players)
    {
        this.players = players
        if(this.selectedId !== this.world.sharedCars.profile?.id && !players.some(car => car.id === this.selectedId))
            this.selectedId = null
        this.dirty = true
        this.draw()
    }

    select(id)
    {
        this.selectedId = id
        this.dirty = true
        this.draw()
    }

    pick(view, event)
    {
        if(!view.markers) return false
        const bounds = view.canvas.getBoundingClientRect()
        const x = event.clientX - bounds.left, y = event.clientY - bounds.top
        if(x < 0 || x >= bounds.width || y < 0 || y >= bounds.height) return false
        const radius = event.pointerType === 'touch' ? 18 : 10
        const hits = []
        const markers = view.self ? [...view.markers, view.self] : view.markers
        for(const car of markers)
        {
            const distance = Math.hypot(car.x - x, car.y - y)
            if(distance <= radius) hits.push({ id: car.id, distance, own: car === view.self })
        }
        if(!hits.length)
        {
            if(view !== this.large) return false
            const distance = place => Math.hypot(this.map.x(place.x) - x, this.map.y(place.y) - y)
            const arcade = distance(places.arcade), mountain = distance(places.mountain)
            if(Math.min(arcade, mountain) > radius) return false
            if(arcade < mountain) window.location.assign('/games/')
            else this.enterMountain()
            return true
        }
        hits.sort((a,b) => a.distance - b.distance || b.own - a.own || a.id.localeCompare(b.id))
        const repeat = view.lastHit?.nearest === hits[0].id && Math.hypot(view.lastHit.x - x, view.lastHit.y - y) < 3
        const next = repeat ? (hits.findIndex(car => car.id === this.selectedId) + 1) % hits.length : 0
        view.lastHit = { x, y, nearest: hits[0].id }
        this.select(hits[next].id)
        return true
    }

    draw()
    {
        const expanded = this.dialog.open
        const view = expanded ? this.large : this.small
        const { canvas, arrow, label } = view
        const { position, quaternion: q } = this.world.physics.car.chassis.body
        const { x, y } = position
        const width = canvas.clientWidth, height = canvas.clientHeight
        if(width < 50 || height < 36) return
        const redraw = this.dirty || !this.map || this.map.x(x) < 5 || this.map.y(y) < 5 || this.map.x(x) > width - 5 || this.map.y(y) > height - 5
        if(redraw)
        {
            this.map = mapProjection(width, height, expanded, [...this.players, position])
            view.markers = this.players.map(car => ({ ...car, x: this.map.x(car.x), y: this.map.y(car.y) }))
            view.selected = view.markers.find(car => car.id === this.selectedId)
            paintMap(canvas, this.map, this.world, expanded, view.markers, view.selected)
            this.dirty = false
        }
        const px = this.map.x(x), py = this.map.y(y)
        const profile = this.world.sharedCars.profile
        view.self = this.online != null && profile ? { id: profile.id, name: profile.name, body: profile.body, x: px, y: py } : null
        const selected = view.self && this.selectedId === view.self.id ? view.self : view.selected
        if(redraw || selected === view.self)
        {
            label.hidden = !selected
            if(selected)
            {
                if(label.textContent !== selected.name) label.textContent = selected.name
                label.style.setProperty('--car-color', bodyColors[selected.body] ?? palette.visitors)
                label.style.left = Math.max(2, Math.min(width - label.offsetWidth - 2, selected.x - label.offsetWidth / 2)) + 'px'
                label.style.top = (selected.y >= label.offsetHeight + 8 ? selected.y - label.offsetHeight - 6 : Math.min(selected.y + 6, height - label.offsetHeight - 2)) + 'px'
            }
            else label.textContent = ''
        }
        const yaw = Math.atan2(2 * (q.w * q.z + q.x * q.y), 1 - 2 * (q.y ** 2 + q.z ** 2))
        arrow.style.transform = 'translate(' + px.toFixed(1) + 'px,' + py.toFixed(1) + 'px) rotate(' + (-yaw).toFixed(3) + 'rad)'
    }
}
