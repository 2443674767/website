import {bindBody} from '../garage/model.js'
import * as T from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { raceSign } from './raceSign.js'
import {onLine, length, halfWidth} from './rcTrack.js'

export function makeScene(canvas) {
    const scene = new T.Scene()
    scene.background = new T.Color(0xd3e3f0)
    scene.fog = new T.FogExp2(0xd3e3f0,.009)
    const renderer = new T.WebGLRenderer({canvas,antialias:true,powerPreference:'high-performance'})
    renderer.setPixelRatio(Math.min(devicePixelRatio,1.7))
    const camera = new T.PerspectiveCamera(62,1,.1,210)
    const sky = new T.HemisphereLight(0xf3f8ff,0xa2b1a9,2.1)
    const sun = new T.DirectionalLight(0xfef9ec,2.3)
    sun.position.set(-45,80,28)
    scene.add(sky,sun)
    const materials = new Map()
    function material(color) {
        if (!materials.has(color)) materials.set(color,new T.MeshStandardMaterial({color,roughness:.86}))
        return materials.get(color)
    }
    function mesh(parent,geo,color,x,y,z) {
        const m = new T.Mesh(geo,material(color)); m.position.set(x,y,z); parent.add(m); return m
    }
    function box(parent,color,x,y,z,w,h,d) {
        return mesh(parent,new T.BoxGeometry(w,h,d),color,x,y,z)
    }
    box(scene,0x8fad79,0,-.28,0,400,.5,400)
    const count=192
    function ribbon(inner,outer,height,colors) {
        const positions=[], shades=[]
        for(let i=0;i<count;i++){
            const a=length*i/count,b=length*(i+1)/count
            const points=[onLine(a,inner),onLine(a,outer),onLine(b,outer),onLine(b,inner)]
            const c=new T.Color(colors[Math.floor(i/2)%colors.length])
            for(const j of [0,1,2,0,2,3]){
                positions.push(points[j].x,height,points[j].z)
                shades.push(c.r,c.g,c.b)
            }
        }
        const g=new T.BufferGeometry()
        g.setAttribute('position',new T.Float32BufferAttribute(positions,3))
        g.setAttribute('color',new T.Float32BufferAttribute(shades,3))
        g.computeVertexNormals()
        scene.add(new T.Mesh(g,new T.MeshStandardMaterial({side:T.DoubleSide,vertexColors:true})))
    }
    ribbon(-halfWidth,halfWidth,.03,[0x48545a])
    for(const edge of [-halfWidth,halfWidth]) ribbon(edge-.37,edge+.37,.045,[0xf2f4f5,0x3c658a])
    // Low track markers make speed and corner entry readable from the chase camera.
    for(let i=0;i<36;i++){
        const p=onLine(i*length/36,halfWidth+1.15)
        mesh(scene,new T.ConeGeometry(.34,.9,8),0xf28643,p.x,.45,p.z)
        const mark=onLine(i*length/36,-halfWidth+1.0)
        const dash=box(scene,0xe2dfc6,mark.x,.053,mark.z,1.3,.018,.11)
        dash.rotation.y=-mark.yaw
    }
    for(let i=0;i<16;i++)for(let j=0;j<2;j++){
        const p=onLine(j*.65,(i-7.5)*.65)
        box(scene,(i+j)%2?0xf7f5e8:0x253442,p.x,.06,p.z,.65,.045,.65)
    }
    // Numbered gantries mark the quarters of the circuit in driving order.
    for(let i=0;i<4;i++){
        const p=onLine(i*length/4)
        const gate=new T.Group();gate.position.set(p.x,0,p.z);gate.rotation.y=-p.yaw;scene.add(gate)
        for(const side of [-1,1]){
            box(gate,0x9eacb9,0,2.25,side*6.2,.5,4.5,.5)
            box(gate,0x315976,0,.45,side*6.2,.8,.9,.8)
        }
        mesh(gate, new RoundedBoxGeometry(.65, 1.3, 13, 2, .18), 0x97a6b8, 0, 4.6, 0)
        const tex = raceSign(i ? '检查点 0' + i : '雷速登 · 起点')
        const face = new T.Mesh(new T.PlaneGeometry(12.7, 1.19), new T.MeshBasicMaterial({map: tex, transparent: true}))
        face.position.set(-.34,4.6,0);face.rotation.y=-Math.PI/2;gate.add(face)
    }
    for(let i=0;i<52;i++){
        const p=onLine(length*i/52,11+(i*7)%14)
        const h=3+(i%4)
        mesh(scene,new T.CylinderGeometry(.26,.4,2,7),0x775239,p.x,.9,p.z)
        mesh(scene,new T.ConeGeometry(1.6+(i%3)*.4,h,7),i%2?0x488470:0x64915d,p.x,1.7+h/2,p.z)
    }
    // Pit awnings and tool benches inside the loop.
    for(let i=0;i<4;i++){
        const x=-22+i*12
        box(scene,0x475861,x,1.25,0,8,2.5,4.5)
        box(scene,i%2?0xe3a343:0x428993,x,2.85,0,9,.7,5.8)
    }
    const car=new T.Group();scene.add(car)
    box(car,0x24323b,0,.50,0,2.55,.32,1.22)
    box(car,0xf05b26,.05,.77,0,2.15,.38,1.15)
    box(car,0x254755,-.18,1.06,0,.96,.36,.94)
    box(car,0xffc44e,.63,.985,0,.77,.06,.28)
    box(car,0x263941,-1.03,1.0,0,.16,.76,.2)
    box(car,0xf6ba39,-1.08,1.36,0,.58,.12,1.63)
    box(car,0x354953,-.48,1.53,.38,.035,1.0,.035)
    for (const side of [-1,1]) {
        box(car,0xfa322c,-1.25,.68,.43*side,.09,.12,.28)
        box(car,0xf7da71,.15,.76,.59*side,.87,.10,.055)
    }
    bindBody(car,[...car.children],body=>{
        body.rotation.x=-Math.PI/2
        body.scale.set(1.25,1.48,1.36)
        body.position.y=.14
    })
    const wheels=[]
    for(const x of [-.78,.84])for(const z of [-.77,.77]){
        const wheel=new T.Group();wheel.position.set(x,.46,z);car.add(wheel)
        const tire=mesh(wheel,new T.CylinderGeometry(.46,.46,.4,14),0x222c2e,0,0,0)
        tire.rotation.x=Math.PI/2
        const hub=mesh(wheel,new T.CylinderGeometry(.22,.22,.41,10),0xe2b35c,0,0,0)
        hub.rotation.x=Math.PI/2
        if(x>0)wheels.push(wheel)
    }
    // A soft footprint grounds the buggy without a dynamic shadow pass.
    const shade=new T.Mesh(new T.CircleGeometry(1,24), new T.MeshBasicMaterial({color:0x1d2829,transparent:true,opacity:.4,depthWrite:false}))
    shade.rotation.x=-Math.PI/2;shade.scale.set(1.65,1.04,1);shade.position.y=.09;car.add(shade)
    const eye=new T.Vector3(), target=new T.Vector3(), gaze=new T.Vector3()
    let width=0,height=0
    return (state,steer,dt,snap=false)=>{
        if(canvas.clientWidth!==width || canvas.clientHeight!==height){
            width=canvas.clientWidth;height=canvas.clientHeight
            renderer.setSize(width,height,false);camera.aspect=width/Math.max(1,height);camera.updateProjectionMatrix()
        }
        car.position.set(state.x,0,state.z);car.rotation.y=-state.yaw
        for(const wheel of wheels)wheel.rotation.y=-steer*.36
        const c=Math.cos(state.yaw),s=Math.sin(state.yaw)
        eye.set(state.x-8*c,4.6,state.z-8*s)
        target.set(state.x+4*c,1.0,state.z+4*s)
        const weight=snap?1:1-Math.exp(-8*dt)
        camera.position.lerp(eye,weight);gaze.lerp(target,weight)
        camera.lookAt(gaze);renderer.render(scene,camera)
    }
}
