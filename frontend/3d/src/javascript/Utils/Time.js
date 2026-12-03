import EventEmitter from './EventEmitter.js'

export default class Time extends EventEmitter
{
    /**
     * Constructor
     */
    constructor()
    {
        super()

        this.start = performance.now()
        this.current = this.start
        this.elapsed = 0
        this.delta = 16

        this.tick = this.tick.bind(this)
        this.ticker = window.requestAnimationFrame(this.tick)
    }

    /**
     * Tick
     */
    tick(current)
    {
        this.ticker = window.requestAnimationFrame(this.tick)

        if(current <= this.current) return
        this.delta = Math.min(current - this.current, 60)
        this.elapsed = current - this.start
        this.current = current

        this.trigger('tick')
    }

    /**
     * Stop
     */
    stop()
    {
        window.cancelAnimationFrame(this.ticker)
    }
}
