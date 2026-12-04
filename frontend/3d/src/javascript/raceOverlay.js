// Keep the world document and its multiplayer session alive behind the game.
const mountainURL = '/race/?mode=mountain'
let panel, frame, previousFocus
export function raceIsOpen() { return Boolean(panel?.open) }

function display() {
    if (!panel) {
        panel = document.createElement('dialog')
        panel.className = 'race-overlay'
        panel.setAttribute('aria-label', '山地越野')
        panel.addEventListener('cancel', event => {
            event.preventDefault()
            closeRace()
        })
        for (const type of ['keydown', 'keyup', 'mousedown']) {
            panel.addEventListener(type, event => event.stopPropagation())
        }
        document.body.append(panel)
    }
    previousFocus = document.activeElement
    const world = window.application?.world
    world?.controls?.releaseActions()
    const chassis = world?.physics?.car?.chassis.body
    chassis?.velocity.setZero()
    chassis?.angularVelocity.setZero()
    frame = document.createElement('iframe')
    frame.title = '云脊越野赛'
    frame.allow = 'gamepad; clipboard-write'
    frame.src = mountainURL
    panel.append(frame)
    panel.showModal()
    frame.focus()
}

export function openMountainRace(replace = false) {
    if (raceIsOpen()) {
        if (replace) frame.contentWindow.location.replace(mountainURL)
        return
    }
    history.pushState({...history.state, raceOverlay: 'mountain'}, '', location.href)
    display()
}

function closeRace() {
    if (raceIsOpen()) history.back()
}

export function bindRaceShortcuts() {
    window.addEventListener('popstate', () => {
        if (history.state?.raceOverlay) {
            if (!raceIsOpen()) display()
        } else if (raceIsOpen()) {
            frame.remove()
            frame = null
            panel.close()
            window.application?.world?.controls?.releaseActions()
            previousFocus?.focus?.({preventScroll: true})
        }
    })
    window.addEventListener('message', event => {
        if (frame && event.source === frame.contentWindow && event.origin === location.origin &&
            event.data === 'return-to-world') closeRace()
    })
    document.querySelector('[data-mountain-open]').onclick = event => {
        if (document.body.classList.contains('choosing-world')) return
        event.preventDefault()
        openMountainRace()
    }
    if (history.state?.raceOverlay) display()
    else if (new URLSearchParams(location.search).has('mountain')) openMountainRace()
}
