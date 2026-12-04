import * as T from 'three'
import {models,observeCar} from './store.js'
import {panels} from './shape.js'

// Bake a little directional shading so the same paint works on the unlit map.
export function carBody(car){
    const group=new T.Group(), positions=[], colors=[]
    const sun=new T.Vector3(.4,-.5,1).normalize()
    for(const {points,color} of panels(car)){
        const vertices=points.map(p=>new T.Vector3(...p))
        const normal=vertices[1].clone().sub(vertices[0]).cross(vertices[2].clone().sub(vertices[0])).normalize()
        const tone=new T.Color(color).multiplyScalar(.72+.28*Math.max(0,normal.dot(sun)))
        for(let i=1;i<vertices.length-1;i++){
            for(const p of [vertices[0],vertices[i],vertices[i+1]]){
                positions.push(p.x,p.y,p.z);colors.push(tone.r,tone.g,tone.b)
            }
        }
    }
    const geometry=new T.BufferGeometry()
    geometry.setAttribute('position',new T.Float32BufferAttribute(positions,3))
    geometry.setAttribute('color',new T.Float32BufferAttribute(colors,3))
    group.add(new T.Mesh(geometry,new T.MeshBasicMaterial({vertexColors:true,side:T.DoubleSide})))
    const m=models[car.model]
    function box(x,y,z,l,w,h,color){
        const mesh=new T.Mesh(new T.BoxGeometry(l,w,h),new T.MeshBasicMaterial({color}))
        mesh.position.set(x,y,z);group.add(mesh)
    }
    for(const side of [-1,1]){
        box(m.length/2-.024,side*m.width*.29,m.belt-.11,.06,.23,.07,'#fff3c2')
        box(-m.length/2+.016,side*m.width*.29,m.belt-.11,.05,.22,.065,'#f04447')
        box(m.frontRoof+.12,side*m.width*.48,m.belt+.08,.12,.12,.075,car.body)
    }
    if(car.model==='traveller'){
        box(-m.length/2-.04,0,m.belt,.16,.41,.37,'#34414a')
        for(const side of [-1,1])box(-.30,side*.29,m.top+.018,1.05,.045,.05,'#424b50')
    }
    return group
}

// Preserve each scene's wheel animation, physics, nameplate and effects.
export function bindBody(parent,originals,place){
    const visibility=originals.map(child=>child.visible)
    let custom=null
    function clear(){
        if(!custom)return
        custom.removeFromParent()
        custom.traverse(part=>{part.geometry?.dispose();part.material?.dispose()})
        custom=null
    }
    const stop=observeCar(car=>{
        clear()
        originals.forEach((part,i)=>{part.visible=!car && visibility[i]})
        if(car){
            custom=carBody(car);place(custom);parent.add(custom)
        }
    })
    return ()=>{stop();clear();originals.forEach((part,i)=>{part.visible=visibility[i]})}
}
