import { Vector3 } from 'three'
import { places } from '../javascript/World/MapLayout.js'

const directions = ['前方', '右前方', '右方', '右后方', '后方', '左后方', '左方', '左前方']
const entryRadius = 8

export function flightDestinations(islands) {
    const destinations = []
    for(const [id, place] of Object.entries(places)) {
        const anchor = islands.getObjectByName('Portal_' + id)
        if(!anchor) continue
        destinations.push({
            id,
            label: id === 'information' ? '白玉京·联系展区' : place.label,
            position: anchor.getWorldPosition(new Vector3())
        })
    }
    return destinations
}

export function flightRoute(destinations, position, heading, selected) {
    let nearest = null, closest = Infinity
    for(const destination of destinations) {
        const distance = destination.position.distanceToSquared(position)
        if(distance < closest) {
            nearest = destination
            closest = distance
        }
    }
    if(!nearest) return null
    const target = destinations.find(destination => destination.id === selected) || nearest
    const x = target.position.x - position.x, z = target.position.z - position.z
    const altitude = Math.round(target.position.y - position.y)
    const angle = Math.atan2(x, -z) + heading
    const sector = Math.round(angle / (Math.PI / 4))
    const direction = Math.hypot(x, z) < 2 && Math.abs(altitude) > 2
        ? (altitude > 0 ? '正上方' : '正下方') : directions[(sector % 8 + 8) % 8]
    return {target, direction, altitude, distance: Math.round(position.distanceTo(target.position)),
        nearby: closest <= entryRadius ** 2 ? nearest : null}
}

export function createDestinationNavigation(root, destinations, motion, openVisit, clearFlightInput) {
    const nav = root.querySelector('.flight-navigation')
    nav.hidden = !destinations.length
    const choose = nav.querySelector('[data-choose]')
    const bearing = nav.querySelector('[data-route]')
    const enter = nav.querySelector('[data-enter]')
    const dialog = root.querySelector('.flight-destinations')
    const list = dialog.querySelector('.flight-destination-list')
    let selected = '', offered = ''

    function display() {
        const route = flightRoute(destinations, motion.position, motion.heading, selected)
        if(!route) return
        const title = (selected ? '目的地' : '最近') + ' · ' + route.target.label
        if(choose.textContent !== title) {
            choose.textContent = title
            choose.setAttribute('aria-label', '选择飞行目的地，' + title)
        }
        const climb = Math.abs(route.altitude) > 2 ? ' · ' + (route.altitude > 0 ? '升' : '降') + Math.abs(route.altitude) + ' m' : ''
        bearing.textContent = route.direction + ' · ' + route.distance + ' m' + climb
        const id = route.nearby?.id || ''
        if(id !== offered) {
            offered = id
            enter.hidden = !id
            enter.textContent = id ? '进入' + route.nearby.label : ''
        }
    }

    function select(id) {
        selected = id
        for(const option of list.children) option.setAttribute('aria-pressed', String(option.dataset.destination === id))
        display()
    }

    for(const {id, label} of [{id:'', label:'最近的岛'}, ...destinations]) {
        const option = document.createElement('button')
        option.type = 'button'
        option.dataset.destination = id
        option.textContent = label
        option.setAttribute('aria-pressed', String(id === selected))
        option.onclick = () => {
            select(id)
            dialog.close()
            root.focus({preventScroll:true})
        }
        list.append(option)
    }
    choose.onclick = () => {
        clearFlightInput()
        dialog.showModal()
        list.querySelector('[aria-pressed="true"]').focus()
    }
    dialog.querySelector('[data-close]').onclick = () => dialog.close()
    enter.onclick = () => {
        const nearby = flightRoute(destinations, motion.position, motion.heading, selected)?.nearby
        if(nearby && nearby.id === offered) openVisit(nearby)
        else display()
    }
    return {display, select}
}
