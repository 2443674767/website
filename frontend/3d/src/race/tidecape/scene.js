import {bindBody} from '../../garage/model.js'
import {observeCar} from '../../garage/store.js'
import * as T from 'three'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'
import { ITEMS, wrap } from './items.js'
import { LIVERIES } from './session.js'

const solid = color => new T.MeshStandardMaterial({color, roughness:.65})
const glow = color => new T.MeshBasicMaterial({color})
function part(group, geometry, material, x=0,y=0,z=0) {
    const mesh=new T.Mesh(geometry,material)
    mesh.position.set(x,y,z);group.add(mesh)
    return mesh
}
function box(group, mat, x,y,z, w,h,d) {
    return part(group,new T.BoxGeometry(w,h,d),mat,x,y,z)
}
function makeCar(color) {
    const root=new T.Group(),paint=solid(color),black=solid('#192a30'),glass=solid('#344f61'),cream=solid('#f3e4bf')
    box(root,black,0,.32,0,1.94,.24,4.35)
    box(root,paint,0,.58,0,1.91,.44,4.26)
    box(root,glass,0,.98,.05,1.5,.59,1.83)
    box(root,paint,0,1.29,.13,1.42,.09,1.43)
    box(root,cream,0,.807,-1.46,.24,.015,1.26)
    box(root,black,0,.96,1.82,2.05,.11,.46)
    for(const side of [-1,1]) {
        box(root,black,side*.6,.84,1.8,.10,.26,.17)
        box(root,glow('#ff5637'),side*.66,.66,2.144,.47,.105,.035)
        box(root,glow('#ffe5b0'),side*.64,.67,-2.145,.52,.12,.035)
        for(const z of [-1.33,1.28]){
            const wheel=part(root,new T.CylinderGeometry(.355,.355,.24,12),black,side*.93,.36,z)
            wheel.rotation.z=Math.PI/2
        }
    }
    const shield=part(root,new T.TorusGeometry(1.9,.065,6,40),glow('#60f5ce'),0,.58,0)
    shield.rotation.x=Math.PI/2;shield.visible=false
    const contact=part(root,new T.CircleGeometry(1,18),new T.MeshBasicMaterial({color:0x17252c,transparent:true,opacity:.31,depthWrite:false}),0,.035,0)
    contact.rotation.x=-Math.PI/2;contact.scale.set(1.17,2.28,1)
    root.userData.shield=shield
    return root
}
function bonnet() {
    const group=new T.Group(), mesh=new T.BufferGeometry()
    mesh.setAttribute('position',new T.Float32BufferAttribute([-1.15,-.71,-.65,1.15,-.71,-.65,.83,-.59,-1.77,-.83,-.59,-1.77],3))
    mesh.setIndex([0,1,2,0,2,3]);mesh.computeVertexNormals()
    const material=solid('#ed704b');material.side=T.DoubleSide
    part(group,mesh,material)
    const stripe=mesh.clone();stripe.scale(.065,1,1);stripe.translate(0,.006,0)
    const cream=solid('#ffe6aa');cream.side=T.DoubleSide;part(group,stripe,cream)
    return group
}
export function sampleAt(car, distance, lane=0) {
    const d=wrap(distance,car.dist.at(-1))
    let lo=0, hi=car.n
    while(lo+1<hi){const mid=(lo+hi)>>1;if(car.dist[mid]<=d)lo=mid;else hi=mid}
    const p=car.p[lo],q=car.p[(lo+1)%car.n],g=car.geom[lo],u=(d-car.dist[lo])/(car.dist[lo+1]-car.dist[lo])
    return {x:p[0]+(q[0]-p[0])*u-g[1]*lane,y:p[2]+(q[2]-p[2])*u+p[3]*lane,z:-(p[1]+(q[1]-p[1])*u+g[0]*lane),yaw:Math.atan2(-g[0],g[1])}
}
function disposeObject(root) {
    const objects=new Set()
    root.traverse(o=>{
        if(o.geometry)objects.add(o.geometry)
        for(const mat of [].concat(o.material||[])){
            objects.add(mat)
            for(const val of Object.values(mat))if(val?.isTexture)objects.add(val)
        }
    })
    for(const obj of objects)obj.dispose()
}
export class CircuitScene {
    constructor(canvas) {
        this.canvas=canvas
        this.renderer=new T.WebGLRenderer({canvas,antialias:true,powerPreference:'high-performance'})
        this.renderer.setPixelRatio(Math.min(devicePixelRatio,1.55))
        this.renderer.outputColorSpace=T.SRGBColorSpace
        this.renderer.toneMapping=T.ACESFilmicToneMapping
        this.scene=new T.Scene()
        this.scene.background=new T.Color('#afd6df')
        this.scene.fog=new T.FogExp2('#c5d8d6',.00027)
        this.scene.add(new T.HemisphereLight(0xf4faff,0xe2c49b,1.35))
        const sun=new T.DirectionalLight(0xffeee3,2.5)
        sun.position.set(-600,900,430);this.scene.add(sun)
        this.cameras=[0,1].map(()=>new T.PerspectiveCamera(67,1,.15,9500))
        for(const c of this.cameras)this.scene.add(c)
        this.hood=bonnet();this.scene.add(this.hood)
        this.dynamic=new T.Group();this.scene.add(this.dynamic)
        this.cars=LIVERIES.map(makeCar);this.dynamic.add(...this.cars)
        const player=this.cars[0]
        this.unbindBody=bindBody(player,player.children.filter(p=>p.geometry?.type==='BoxGeometry'),body=>{
            body.rotation.order='YXZ';body.rotation.set(-Math.PI/2,Math.PI/2,0)
            body.scale.set(2.03,1.85,1.62)
        })
        this.unbindPaint=observeCar(car=>{this.paint=car})
        this.stations=[];this.traps=new Map()
        this.padGeometry=new T.BoxGeometry(3.9,.09,2.2)
        this.padMaterial=glow('#e7aa42')
        this.resize()
    }
    async load(bytes) {
        const gltf=await new GLTFLoader().parseAsync(bytes,'')
        if(this.disposed){disposeObject(gltf.scene);return}
        this.scene.add(gltf.scene)
    }
    setSession(session) {
        this.session=session
        for(const o of this.traps.values())this.dynamic.remove(o)
        this.traps.clear()
        if(this.stations.length)return
        const geo=new T.OctahedronGeometry(.89), mat=glow('#7be4dd')
        for(const station of session.items.stations) {
            const root=new T.Group(), spot=sampleAt(session.racers[0].car,station.s)
            root.position.set(spot.x,spot.y,spot.z);root.rotation.y=spot.yaw
            const crystal=mat.clone()
            const left=part(root,geo,crystal,-3.1,1.7),right=part(root,geo,crystal,3.1,1.7)
            const band=box(root,mat,0,.06,0,13,.035,.25)
            this.dynamic.add(root);this.stations.push({root,crystal,left,right,band})
        }
    }
    resize(){
        this.width=Math.max(1,this.canvas.clientWidth);this.height=Math.max(1,this.canvas.clientHeight)
        this.renderer.setSize(this.width,this.height,false)
    }
    updateObjects(){
        const session=this.session,clock=session.items.clock
        for(const r of session.racers){
            const o=this.cars[r.id],car=r.car
            o.position.set(car.x,car.height,-car.y)
            o.rotation.order='YXZ';o.rotation.set(car.pitch,car.yaw-Math.PI/2,car.bank)
            o.userData.shield.visible=r.shield>0
        }
        for(const [i,box] of this.stations.entries()){
            const station=session.items.stations[i];box.root.visible=station.ready<=clock
            box.crystal.color.set(ITEMS[station.kind].color)
            box.left.rotation.y=box.right.rotation.y=clock*1.8
            box.left.position.y=box.right.position.y=1.8+.22*Math.sin(clock*2+i)
        }
        const alive=new Set()
        for(const trap of session.items.traps){
            alive.add(trap.id)
            if(this.traps.has(trap.id))continue
            const p=sampleAt(session.racers[0].car,trap.s,trap.lane)
            const mesh=part(this.dynamic,this.padGeometry,this.padMaterial,p.x,p.y+.09,p.z)
            mesh.rotation.y=p.yaw;this.traps.set(trap.id,mesh)
        }
        for(const [id,o] of this.traps)if(!alive.has(id)){this.dynamic.remove(o);this.traps.delete(id)}
    }
    render(menu=false){
        if(!this.session)return
        const renderer=this.renderer,session=this.session
        this.updateObjects()
        const count=menu?1:session.humans
        renderer.setScissorTest(true)
        for(let i=0;i<count;i++){
            const cam=this.cameras[i],r=session.racers[i],s=r.car
            const y=Math.round((count-i-1)*this.height/count),height=Math.round((count-i)*this.height/count)-y
            cam.aspect=this.width/height;cam.fov=count===2?54:67;cam.updateProjectionMatrix()
            renderer.setViewport(0,y,this.width,height);renderer.setScissor(0,y,this.width,height)
            if(menu){
                const p=sampleAt(s,s.dist[218],-1),aim=sampleAt(s,s.dist[244],0)
                cam.up.set(0,1,0);cam.position.set(p.x,p.y+3.6,p.z);cam.lookAt(aim.x,aim.y+7,aim.z)
                this.hood.visible=false
            }else{
                const ct=Math.cos(s.yaw),st=Math.sin(s.yaw),g=s.geom[s.i]
                const tilt=s.pitch*(ct*g[0]+st*g[1])+s.bank*(-ct*g[1]+st*g[0])
                cam.up.set(-g[0]*s.pitch+g[1]*s.bank,1,g[1]*s.pitch+g[0]*s.bank).normalize()
                cam.position.set(s.x,s.height+1.48,-s.y)
                cam.lookAt(s.x+ct*30,cam.position.y+(tilt-.048)*30,-s.y-st*30)
                cam.add(this.hood);this.hood.children[0].material.color.set(i===0 && this.paint ? this.paint.body : LIVERIES[i]);this.hood.visible=true;this.cars[i].visible=false
            }
            renderer.render(this.scene,cam);this.cars[i].visible=true
        }
        renderer.setScissorTest(false)
    }
    dispose(){
        this.unbindPaint();this.unbindBody();this.disposed=true;disposeObject(this.scene);this.padGeometry.dispose();this.padMaterial.dispose()
        this.renderer.dispose();this.renderer.forceContextLoss()
    }
}
