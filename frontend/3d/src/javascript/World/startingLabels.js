import * as THREE from 'three'
import gsap from 'gsap'

export function startingLabels(container, action) {
    const makeLabel = (text, ready) =>
    {
        const canvas = document.createElement('canvas')
        canvas.width = 640
        canvas.height = 180
        const ctx = canvas.getContext('2d')
        ctx.fillStyle = ready ? '#005fc7' : '#eaf1f8'
        ctx.beginPath()
        ctx.roundRect(6, 6, 628, 168, 84)
        ctx.fill()
        ctx.font = '600 68px -apple-system, BlinkMacSystemFont, "PingFang SC", system-ui, sans-serif'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillStyle = ready ? '#ffffff' : '#26384e'
        ctx.fillText(text, 320, 92)
        const texture = new THREE.CanvasTexture(canvas)
        texture.colorSpace = THREE.SRGBColorSpace
        const material = new THREE.SpriteMaterial({map: texture, transparent: true, depthTest: false, depthWrite: false, opacity: ready ? 0 : 1})
        const mesh = new THREE.Sprite(material)
        mesh.renderOrder = 2
        mesh.scale.set(3.45, .97, 1)
        mesh.position.z = .12
        container.add(mesh)
        return mesh
    }
    return {loadingLabel: makeLabel('加载地图', false), startLabel: makeLabel(action, true)}
}

export function revealStartLabel(border, label) {
    gsap.to(border.material.uniforms.uAlpha, { value: 0.3, duration: 0.3 })
    gsap.to(label.material, { opacity: 1, duration: 0.3, delay: 0.3 })
}
