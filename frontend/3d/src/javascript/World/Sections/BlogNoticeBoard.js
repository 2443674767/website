import { finish, labelFont, panel } from '../sceneInterface.js'
import * as THREE from 'three'
import { websiteUrl, avatarSource } from '../../blogClient.js'

export default class BlogNoticeBoard
{
    constructor(x, y, z)
    {
        this.canvas = document.createElement('canvas')
        this.canvas.width = 1024
        this.canvas.height = 512
        this.context = this.canvas.getContext('2d')
        this.texture = new THREE.CanvasTexture(this.canvas)
        this.texture.colorSpace = THREE.SRGBColorSpace
        this.mesh = new THREE.Mesh(new THREE.PlaneGeometry(6.5, 3.25), new THREE.MeshBasicMaterial({ map: this.texture }))
        this.mesh.rotation.x = Math.PI / 2
        this.mesh.position.set(x, y, z)
        this.mesh.userData.blogArea = 'friends'
        this.setNotices([])
    }

    setNotices(entries)
    {
        if(this.entries?.length === entries.length && entries.every((entry, i) =>
            entry.id === this.entries[i].id && entry.revision === this.entries[i].revision)) return
        const revision = this.entries = entries
        const avatars = new Map()
        this.draw(entries, avatars)
        for(const entry of entries)
        {
            const url = avatarSource(entry.avatar)
            if(!url) continue
            const image = new Image()
            image.crossOrigin = 'anonymous'
            image.referrerPolicy = 'no-referrer'
            image.onload = () =>
            {
                if(revision !== this.entries) return
                avatars.set(entry.id, image)
                this.draw(entries, avatars)
            }
            image.src = url
        }
    }

    draw(entries, avatars)
    {
        const ctx = this.context
        ctx.fillStyle = finish.silver
        ctx.fillRect(0, 0, 1024, 512)
        panel(ctx, 6, 6, 1012, 500, 32, finish.fog)
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.font = labelFont(50)
        ctx.fillStyle = finish.ink
        ctx.fillText('友链公告栏', 512, 69)
        if(!entries.length)
        {
            panel(ctx, 218, 166, 588, 194, 32, finish.white)
            ctx.fillStyle = finish.secondary
            ctx.font = labelFont(38, 500)
            ctx.fillText('暂无公告', 512, 265)
            this.texture.needsUpdate = true
            return
        }
        const width = 260
        for(const [index, entry] of entries.entries())
        {
            const x = 512 + (index - (entries.length - 1) / 2) * 305
            ctx.save()
            ctx.translate(x, 294)
            panel(ctx, -width / 2, -147, width, 307, 25, finish.silver)
            panel(ctx, -width / 2, -150, width, 306, 25, finish.white)
            ctx.save()
            ctx.beginPath()
            ctx.arc(0, -70, 35, 0, Math.PI * 2)
            ctx.clip()
            const avatar = avatars.get(entry.id)
            if(avatar)
            {
                const size = Math.min(avatar.naturalWidth, avatar.naturalHeight)
                ctx.drawImage(avatar, (avatar.naturalWidth - size) / 2, (avatar.naturalHeight - size) / 2, size, size, -35, -105, 70, 70)
            }
            else
            {
                ctx.fillStyle = finish.fog
                ctx.fillRect(-35, -105, 70, 70)
                ctx.fillStyle = finish.blue
                ctx.font = labelFont(34)
                ctx.fillText(Array.from(entry.title)[0] ?? '?', 0, -68)
            }
            ctx.restore()
            ctx.fillStyle = finish.ink
            ctx.font = labelFont(29)
            ctx.fillText(this.short(entry.title, 12), 0, -8, width - 30)
            ctx.font = labelFont(23, 400)
            const motto = Array.from((entry.body ?? '').replace(/\s+/g, ' ')).slice(0, 28)
            for(let line = 0; line < 2; line++) ctx.fillText(motto.slice(line * 14, line * 14 + 14).join(''), 0, 37 + line * 30, width - 33)
            const href = websiteUrl(entry.url)
            if(href)
            {
                ctx.fillStyle = finish.blue
                ctx.font = labelFont(21, 500)
                ctx.fillText(this.short(new URL(href).hostname, 24), 0, 109, width - 30)
            }
            ctx.restore()
        }
        this.texture.needsUpdate = true
    }

    short(text, limit)
    {
        const chars = Array.from(text)
        return chars.length > limit ? chars.slice(0, limit - 1).join('') + '…' : text
    }
}
