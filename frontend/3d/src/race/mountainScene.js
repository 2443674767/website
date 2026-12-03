import {stickers} from '../javascript/World/mapStickers.js'
import * as T from 'three'
import { raceSign } from './raceSign.js'

// Integrate the server's curvature by chainage so steering and the rendered road agree.
function survey(route) {
    const xy=[{x:0,y:0,a:0}]
    const end=route.at(-1)[0]
    let section=0
    for(let s=1;s<=end;s++){
        if(s-1>=route[section+1][0])section++
        const last=xy[s-1], turn=route[section][2],mid=last.a+turn/2
        xy.push({x:last.x+Math.cos(mid),y:last.y+Math.sin(mid),a:last.a+turn})
    }
    return (s,d=0,h)=>{
        const i=Math.max(0,Math.min(end-1,Math.floor(s))),t=s-i,p=xy[i],q=xy[i+1]
        const a=p.a+(q.a-p.a)*t
        if(h===undefined){
            let j=1
            while(j<route.length-1 && s>route[j][0])j++
            const [s0,h0]=route[j-1],[s1,h1]=route[j]
            h=h0+(s-s0)*(h1-h0)/(s1-s0)
        }
        return {x:p.x+(q.x-p.x)*t-Math.sin(a)*d,y:p.y+(q.y-p.y)*t+Math.cos(a)*d,z:h,a}
    }
}

export function mountainScene(canvas,route,gaps,cars){
    const at=survey(route),end=route.at(-1)[0]
    const scene=new T.Scene()
    scene.background=new T.Color(0xd3e3f0);scene.fog=new T.FogExp2(0xd3e3f0,.0041)
    const renderer=new T.WebGLRenderer({canvas,antialias:true,powerPreference:'high-performance'})
    renderer.setPixelRatio(Math.min(devicePixelRatio,1.65))
    const camera=new T.PerspectiveCamera(67,1,.12,1300);camera.up.set(0,0,1)
    scene.add(new T.HemisphereLight(0xf5f8fd,0x8f98a1,1.8))
    const sun=new T.DirectionalLight(0xfff1dd,2);sun.position.set(-90,-80,140);scene.add(sun)
    const geos=new Set(),mats=new Set(),batches=new Map()
    const box=new T.BoxGeometry(),pine=new T.ConeGeometry(1,1,7).rotateX(Math.PI/2)
    const rock=new T.IcosahedronGeometry(1,0)
    const dummy=new T.Object3D()
    function prop(geo,color,x,y,z,w,l,h,angle=0){
        if(!batches.has(geo))batches.set(geo,[])
        dummy.position.set(x,y,z);dummy.scale.set(w,l,h);dummy.rotation.set(0,0,angle);dummy.updateMatrix()
        batches.get(geo).push([dummy.matrix.clone(),new T.Color(color)])
    }
    let seed=1024
    const rand=()=>((seed=(1664525*seed+1013904223)>>>0)/4294967296)
    const positions=[],colors=[]
    function triangle(a,b,c,color){
        const tint=new T.Color(color)
        for(const p of [a,b,c]){positions.push(p.x,p.y,p.z);colors.push(tint.r,tint.g,tint.b)}
    }
    function strip(s,t,l,r,lo,hi,color,lo2=lo,hi2=hi){
        const a=at(s,l),b=at(s,r),c=at(t,r),d=at(t,l)
        a.z+=lo;b.z+=hi;c.z+=hi2;d.z+=lo2
        triangle(a,c,b,color);triangle(a,d,c,color)
    }
    for(let s=-20;s<end+15;s++){
        const t=s+1
        const gap=gaps.find(([a,b])=>s>=a && s<b)
        const bridge=gaps.some(([a,b])=>s>=a-16 && s<b+28)
        if(!gap){
            const gravel=s%11===0?0xa77e60:0xb28a67
            strip(s,t,-6.4,6.4,0,0,bridge?(s%2?0x86624e:0x977055):gravel)
            for(const side of [-1,1])strip(s,t,side*6,side*6.35,.025,.025,bridge?0xe6b663:0xd9b894)
            if(!bridge)for(const d of [-2.1,2.1])strip(s,t,d-.42,d+.42,.016,.016,0xa37c5f)
        }
        if(bridge){
            const [a,b]=gaps.find(([a,b])=>s>=a-16 && s<b+28)
            const lower=n=>-9*(1-Math.min(1,Math.max(0,(n-b)/28)))
            strip(s,t,-7,7,lower(s)-.04,lower(s)-.04,0x946b56,lower(t)-.04,lower(t)-.04)
            if(!gap && s%6===0){for(const side of [-1,1]){
                const p=at(s,side*6.4);prop(box,0x705141,p.x,p.y,p.z-4,.55,.55,9,p.a)
            }}
        }
        for(const side of [-1,1]){
            const tone=side>0?0xa9a077:0x9c976c
            const drop=bridge?-10:0
            strip(s,t,side*6.4,side*12,drop,drop-1.3,tone)
            const cliff=side>0?0xa97760:0xb68766
            strip(s,t,side*12,side*18,drop-1.3,drop-10,cliff)
            strip(s,t,side*18,side*26,drop-10,drop-21,0x906957)
            if(s%7===0 && !bridge){
                const p=at(s,side*(7.8+rand()*3))
                if(rand()>.45){
                    const h=2+rand()*4
                    prop(box,0x674b37,p.x,p.y,p.z-.3,.38,.4,2,p.a)
                    prop(pine,rand()>.5?0x4d715a:0x688464,p.x,p.y,p.z+h*.42,h*.32,h*.32,h,p.a)
                }else{prop(rock,0xb69d81,p.x,p.y,p.z-.4,1.2,1,.9,rand()*4)}
            }
        }
        if(s%24===0 && !bridge){
            const p=at(s,-6.55)
            prop(box,0xf6d98b,p.x,p.y,p.z+.65,.26,.26,1.3,p.a)
            prop(box,0x8c4e34,p.x,p.y,p.z+1.03,.28,.28,.24,p.a)
        }
    }
    const terrain=new T.BufferGeometry();terrain.setAttribute('position',new T.Float32BufferAttribute(positions,3));terrain.setAttribute('color',new T.Float32BufferAttribute(colors,3));terrain.computeVertexNormals()
    const ground=new T.MeshStandardMaterial({vertexColors:true,side:T.DoubleSide,flatShading:true})
    geos.add(terrain);mats.add(ground);scene.add(new T.Mesh(terrain,ground))
    // Distant ridges and a turquoise valley floor beneath the timber spans.
    for(let i=0;i<66;i++){
        const p=at(rand()*end),a=rand()*Math.PI*2,r=180+rand()*220,h=75+rand()*95
        const x=p.x+Math.cos(a)*r,y=p.y+Math.sin(a)*r
        // Keep mountains clear of the traversable ribbon even at hairpin turns.
        let clear=true
        for(let s=0;s<=end;s+=12){const q=at(s);if(Math.hypot(q.x-x,q.y-y)<78){clear=false;break}}
        if(clear)prop(pine,i%2?0x9b8891:0xbb9a91,x,y,h*.5-38,46+rand()*22,48,h,a)
    }
    prop(box,0x70a6a1,200,150,-38,2200,2200,1)
    function banner(s,label,caution = false){
        const p=at(s),w=14
        for(const side of [-1,1]){
            const foot=at(s,side*w/2)
            prop(box,0xa5b3c2,foot.x,foot.y,foot.z+2.55,.42,.42,5.1,p.a)
        }
        const tex = raceSign(label, caution)
        const mat = new T.MeshBasicMaterial({map: tex, side: T.DoubleSide, transparent: true})
        const geo = new T.PlaneGeometry(w, 1.7)
        const flag=new T.Mesh(geo,mat);flag.position.set(p.x,p.y,p.z+4.7)
        flag.rotation.order='ZXY';flag.rotation.set(Math.PI/2,0,p.a-Math.PI/2,'ZXY')
        mats.add(mat);geos.add(geo);scene.add(flag)
    }
    banner(7, '云脊 · 山脚营地')
    banner(313, '断桥 · 加速飞跃', true)
    banner(630, '双峰峡 · 起跳坡', true)
    banner(end, '山顶 · 终点')
    for(const [geo,items] of batches){
        const mat=new T.MeshStandardMaterial({flatShading:true})
        const mesh=new T.InstancedMesh(geo,mat,items.length)
        items.forEach(([matrix,color],i)=>{mesh.setMatrixAt(i,matrix);mesh.setColorAt(i,color)})
        scene.add(mesh);mats.add(mat);geos.add(geo)
    }
    const crateArt=document.createElement('canvas')
    crateArt.width=crateArt.height=96
    const ink=crateArt.getContext('2d')
    ink.fillStyle='#174d74';ink.fillRect(0,0,96,96)
    ink.strokeStyle='#accff3';ink.lineWidth=4;ink.beginPath();ink.roundRect(6,6,84,84,14);ink.stroke()
    ink.fillStyle='#ffffff';ink.font='bold 74px system-ui';ink.textAlign='center';ink.fillText('?',48,74)
    const crateMap=new T.CanvasTexture(crateArt);crateMap.colorSpace=T.SRGBColorSpace
    const crateMat=new T.MeshBasicMaterial({map:crateMap})
    const oilMat=new T.MeshBasicMaterial({color:0x282235,side:T.DoubleSide,polygonOffset:true,polygonOffsetFactor:-2})
    const oilGeo=new T.CircleGeometry(1,15)
    mats.add(crateMat);mats.add(oilMat);geos.add(oilGeo)
    const crates=[],puddles=new Map(),emotes=new Map()
    function paintSupplies(room,now){
        for(const [i,boxState] of (room.Boxes||[]).entries()){
            let crate=crates[i]
            if(!crate){
                const p=at(boxState.S,boxState.D)
                crate=new T.Mesh(box,crateMat);crate.position.set(p.x,p.y,p.z+1.05)
                crate.scale.setScalar(1.25);scene.add(crate);crates[i]=crate
            }
            crate.visible=boxState.Ready<=now;crate.rotation.z=i+now*.001
        }
        const oil=room.Oil||[]
        for(const [id,mesh] of puddles)if(!oil.some(o=>o.ID===id)){scene.remove(mesh);puddles.delete(id)}
        for(const o of oil){
            if(puddles.has(o.ID))continue
            const p=at(o.S,o.D,o.H+.10),mesh=new T.Mesh(oilGeo,oilMat)
            mesh.position.set(p.x,p.y,p.z);mesh.scale.set(1.8,1.5,1)
            mesh.rotation.set(0,-Math.atan(at(o.S+1).z-at(o.S).z),p.a,'ZYX')
            scene.add(mesh);puddles.set(o.ID,mesh)
        }
    }
    function paintSticker(entry,p,pos,now){
        const active=p.Sticker && now-p.StickerAt<2600
        if(!active){if(entry.sticker)entry.sticker.visible=false;return}
        if(!emotes.has(p.Sticker)){
            const art=stickers.find(sticker=>sticker.key===p.Sticker)
            if(!art)return
            const map=new T.TextureLoader().load(art.image);map.colorSpace=T.SRGBColorSpace
            const mat=new T.SpriteMaterial({map,depthWrite:false,toneMapped:false})
            emotes.set(p.Sticker,mat);mats.add(mat)
        }
        if(!entry.sticker){entry.sticker=new T.Sprite(emotes.get(p.Sticker));scene.add(entry.sticker)}
        const sprite=entry.sticker;sprite.material=emotes.get(p.Sticker);sprite.visible=true
        const img=sprite.material.map.image
        sprite.scale.set(2.5,img?.width?2.5*img.height/img.width:2,1)
        sprite.center.set(.5,0);sprite.position.set(pos.x,pos.y,pos.z+2.4)
    }
    const entries=new Map(),eye=new T.Vector3(),target=new T.Vector3(),gaze=new T.Vector3()
    let closed=false,width=0,height=0,first=true
    return {
        draw(packet,dt){
            paintSupplies(packet.room,packet.now)
            const drivers=packet.room.Cars.filter(p=>!p.Left)
            for(const [id,entry] of entries)if(!drivers.some(p=>p.id===id)){
                entry.sticker?.removeFromParent();entry.model?.root.removeFromParent();entry.model?.dispose();entries.delete(id)
            }
            for(const p of drivers){
                let entry=entries.get(p.id)
                if(!entry){entry={s:p.S,d:p.D,h:p.H,a:p.Yaw,pitch:p.Pitch};entries.set(p.id,entry)}
                if(!entry.model && !entry.loading && performance.now()>(entry.retry||0)){
                    entry.loading=true
                    cars.mountainCar(p,p.id===packet.me).then(model=>{
                        if(closed || entries.get(p.id)!==entry){model.dispose();return}
                        entry.model=model;scene.add(model.root)
                    }).catch(()=>{entry.retry=performance.now()+2000}).finally(()=>{entry.loading=false})
                }
                const k=Math.abs(entry.s-p.S)>10?1:1-Math.exp(-15*dt)
                entry.s+=(p.S-entry.s)*k;entry.d+=(p.D-entry.d)*k;entry.h+=(p.H-entry.h)*k
                entry.a+=Math.atan2(Math.sin(p.Yaw-entry.a),Math.cos(p.Yaw-entry.a))*k
                entry.pitch+=(p.Pitch-entry.pitch)*k
                const pos=at(entry.s,entry.d,entry.h+.77),yaw=pos.a+entry.a
                paintSticker(entry,p,pos,packet.now)
                if(entry.model){
                    entry.model.root.position.set(pos.x,pos.y,pos.z)
                    entry.model.root.rotation.set(0,-entry.pitch,yaw,'ZYX')
                    for(const wheel of entry.model.wheels)wheel.tire.rotation.y+=dt*p.Speed*3
                }
                if(p.id===packet.me){
                    const c=Math.cos(yaw),s=Math.sin(yaw)
                    eye.set(pos.x-c*7.7,pos.y-s*7.7,pos.z+3.5)
                    target.set(pos.x+c*5,pos.y+s*5,pos.z+1+Math.sin(entry.pitch)*3)
                    const w=first?1:1-Math.exp(-10*dt)
                    camera.position.lerp(eye,w);gaze.lerp(target,w);camera.lookAt(gaze);first=false
                }
            }
            if(canvas.clientWidth!==width || canvas.clientHeight!==height){
                width=canvas.clientWidth;height=canvas.clientHeight
                renderer.setSize(width,height,false);camera.aspect=width/Math.max(1,height);camera.updateProjectionMatrix()
            }
            renderer.render(scene,camera)
        },
        dispose(){
            closed=true
            for(const entry of entries.values())entry.model?.dispose()
            for(const g of geos)g.dispose()
            for(const m of mats){m.map?.dispose();m.dispose()}
            renderer.dispose()
        }
    }
}
