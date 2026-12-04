const preference = 'flight.music.enabled'

export function bindFlightMusic(audio, button, signal) {
    let enabled = true
    try { enabled = localStorage.getItem(preference) !== 'false' } catch {}
    audio.src = import.meta.env.BASE_URL + 'sounds/flight/liu-shui.mp3'
    audio.volume = 0.32

    function display() {
        const playing = !audio.paused && !audio.error
        button.setAttribute('aria-pressed', String(playing))
        button.title = (playing ? '暂停' : '播放') + '飞行配乐《流水》'
        button.textContent = playing ? '音乐开' : '音乐关'
    }
    function update() {
        if (enabled && !document.hidden) audio.play().catch(display)
        else audio.pause()
        display()
    }
    button.addEventListener('click', () => {
        enabled = audio.paused || Boolean(audio.error)
        if (audio.error) audio.load()
        try { localStorage.setItem(preference, String(enabled)) } catch {}
        update()
    }, {signal})
    for (const event of ['playing', 'pause', 'error']) audio.addEventListener(event, display, {signal})
    document.addEventListener('visibilitychange', update, {signal})
    signal.addEventListener('abort', () => audio.pause(), {once:true})
    update()
}
