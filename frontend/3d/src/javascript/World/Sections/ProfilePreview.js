import '../../../style/boardPreview.css'

export default class ProfilePreview
{
    constructor(dialog, viewport, signal)
    {
        this.viewport = viewport
        this.play = dialog.querySelector('.board-preview-play')
        this.native = dialog.querySelector('.board-preview-native')
        this.play.addEventListener('click', () => this.frame ? this.pause() : this.start())
        this.native.addEventListener('click', () =>
        {
            this.reset(true)
            viewport.scrollTo(0, 0)
        })

        for(const event of ['wheel', 'pointerdown', 'keydown'])
            viewport.addEventListener(event, () => this.pause(), { passive: true })
        signal?.addEventListener('abort', () => this.pause(), {once: true})
        document.addEventListener('visibilitychange', () =>
        {
            if(document.hidden) this.pause()
        }, {signal})
        window.matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change', event =>
        {
            if(event.matches) this.pause()
        }, {signal})
    }

    reset(enabled)
    {
        this.pause()
        this.viewport.classList.remove('is-playing-preview')
        this.play.hidden = !enabled
        this.play.textContent = '播放滚动预览'
        this.native.hidden = true
    }

    pause()
    {
        if(!this.frame) return
        cancelAnimationFrame(this.frame)
        this.frame = 0
        this.play.textContent = '继续滚动'
    }

    start()
    {
        const viewport = this.viewport
        viewport.classList.add('is-playing-preview')
        this.native.hidden = false
        const bottom = () => Math.max(0, viewport.scrollHeight - viewport.clientHeight)
        if(viewport.scrollTop >= bottom() - 1) viewport.scrollTop = 0
        this.play.textContent = '暂停滚动'

        let position = viewport.scrollTop
        let previous = performance.now()
        const advance = now =>
        {
            const delta = Math.min(100, now - previous) / 1000
            previous = now
            position += delta * Math.max(36, Math.min(64, viewport.clientHeight * 0.08))
            viewport.scrollTop = position
            if(position >= bottom())
            {
                this.frame = 0
                this.play.textContent = '重新播放'
                return
            }
            this.frame = requestAnimationFrame(advance)
        }
        this.frame = requestAnimationFrame(advance)
    }
}
