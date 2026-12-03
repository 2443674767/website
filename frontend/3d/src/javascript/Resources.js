import * as THREE from 'three'
import EventEmitter from './Utils/EventEmitter.js'
import Loader from './Utils/Loader.js'
import groups from './resourceGroups.js'
import createModelResolver from './modelUrls.js'

export default class Resources extends EventEmitter
{
    constructor(load, resolveModels)
    {
        super()
        this.items = {}
        this.pending = new Map()
        this.queue = []
        this.active = 0
        this.load = load || new Loader().load
        this.resolveModels = resolveModels || createModelResolver(
            __MODEL_RELEASE_VERSION__, fetch, import.meta.env.DEV || window.location.hostname === 'www.zhangyuan.click'
        )
    }

    loadGroup(name, onLoaded)
    {
        const assets = groups[name]
        const missing = assets.filter(asset => !this.pending.has(asset.name))
        if(missing.length)
        {
            const urls = this.resolveModels(missing.map(asset => asset.name))
            for(const asset of missing)
            {
                const promise = urls.then(sources => new Promise((resolve, reject) =>
                {
                    this.queue.push({ asset: { ...asset, source: sources[asset.name] }, resolve, reject })
                    this.drain()
                })).catch(() =>
                {
                    this.pending.delete(asset.name)
                    throw new Error('无法加载模型资源：' + asset.name)
                })
                this.pending.set(asset.name, promise)
            }
        }
        return Promise.all(assets.map(asset => this.pending.get(asset.name).then(() => onLoaded?.())))
    }

    drain()
    {
        while(this.active < 4 && this.queue.length)
        {
            const job = this.queue.shift()
            this.active++
            this.load(job.asset).then(data =>
            {
                this.items[job.asset.name] = data
                if(job.asset.type === 'texture')
                {
                    const texture = new THREE.Texture(data)
                    if(job.asset.name.startsWith('matcap')) texture.colorSpace = THREE.SRGBColorSpace
                    texture.needsUpdate = true
                    this.items[job.asset.name + 'Texture'] = texture
                }
                job.resolve()
            }).catch(job.reject).finally(() =>
            {
                this.active--
                this.drain()
            })
        }
    }

    loadStartup(cyberTruck)
    {
        const car = cyberTruck ? 'cyberTruck' : 'defaultCar'
        const total = groups.core.length + groups[car].length
        let loaded = 0
        const progress = () => this.trigger('progress', [++loaded / total])
        return Promise.all([this.loadGroup('core', progress), this.loadGroup(car, progress)])
    }
}
