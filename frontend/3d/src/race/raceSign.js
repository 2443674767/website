import { CanvasTexture, SRGBColorSpace } from 'three'

// The icon remains legible at driving distance, before the sign text can be read.
export function raceSign(text, caution = false) {
    const canvas = document.createElement('canvas')
    canvas.width = 768
    canvas.height = 96
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#f4f7fb'
    ctx.beginPath()
    ctx.roundRect(2, 2, 764, 92, 28)
    ctx.fill()

    ctx.fillStyle = caution ? '#884605' : '#005fc7'
    ctx.beginPath()
    ctx.arc(61, 48, 31, 0, Math.PI * 2)
    ctx.fill()
    ctx.fillStyle = '#ffffff'
    ctx.font = '700 44px system-ui'
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(caution ? '!' : '↑', 61, 49)
    ctx.fillStyle = '#192a40'
    ctx.font = '600 48px -apple-system, BlinkMacSystemFont, "PingFang SC", system-ui, sans-serif'
    ctx.fillText(text, 422, 49, 610)

    const texture = new CanvasTexture(canvas)
    texture.colorSpace = SRGBColorSpace
    return texture
}
