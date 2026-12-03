import { Sprite, SpriteMaterial, SRGBColorSpace, TextureLoader } from 'three'

// The scene and both car types use the same world-space coordinates.
// Keep the billboard upright even when the car rolls or flips.
export default class CarStickers
{
    constructor(container)
    {
        this.container = container
        this.active = new Map()
        this.materials = new Map()
        this.loader = new TextureLoader()
    }

    show(message, image, remaining)
    {
        const previous = this.active.get(message.playerId)
        const sequence = Number(message.id.split('-')[1])
        if(previous && (message.time < previous.time ||
            (message.time === previous.time && sequence <= previous.sequence))) return

        let material = this.materials.get(image)
        if(!material)
        {
            const map = this.loader.load(image, undefined, undefined, () => {
                this.materials.delete(image)
                material.dispose()
                map.dispose()
            })
            map.colorSpace = SRGBColorSpace
            material = new SpriteMaterial({ map, depthWrite: false, toneMapped: false })
            this.materials.set(image, material)
        }
        const sprite = previous?.sprite ?? new Sprite(material)
        sprite.material = material
        sprite.center.set(.5, 0)
        if(!previous)
        {
            sprite.visible = false
            this.container.add(sprite)
        }
        this.active.set(message.playerId, { sprite, time: message.time, sequence, until: performance.now() + remaining })
    }

    update(now, selfId, selfPosition, peers)
    {
        for(const [id, { sprite, until }] of this.active)
        {
            if(now >= until)
            {
                sprite.removeFromParent()
                this.active.delete(id)
                continue
            }
            const position = id === selfId ? selfPosition : peers.get(id)?.root.position
            const image = sprite.material.map.image
            sprite.visible = Boolean(position && image?.width)
            if(!sprite.visible) continue
            sprite.position.copy(position)
            sprite.position.z += 2.3
            sprite.scale.set(2.2, 2.2 * image.height / image.width, 1)
        }
    }

    clear()
    {
        for(const { sprite } of this.active.values()) sprite.removeFromParent()
        this.active.clear()
    }
}
