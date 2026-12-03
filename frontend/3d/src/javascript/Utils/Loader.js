import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'
import { DRACOLoader } from 'three/examples/jsm/loaders/DRACOLoader.js'

export default class Loader
{
    constructor()
    {
        const draco = new DRACOLoader()
        draco.setDecoderPath(new URL('draco/gltf/', document.baseURI).href)
        draco.setWorkerLimit(2)
        const gltf = new GLTFLoader().setDRACOLoader(draco)

        this.load = asset =>
        {
            if(asset.type !== 'texture') return gltf.loadAsync(asset.source)
            return new Promise((resolve, reject) =>
            {
                const image = new Image()
                image.onload = () => resolve(image)
                image.onerror = () => reject(new Error('无法加载 ' + asset.source))
                image.src = asset.source
            })
        }
    }
}
