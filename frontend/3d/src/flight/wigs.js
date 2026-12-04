import * as T from 'three'

// Ellipsoids in the Petrel's local Y-up space. Each silhouette has a different crown.
const styles = [
    {name:'双丸子', tufts:[[0,.32,0,.31,.14,.33],[-.27,.48,.02,.18,.18,.18],[.27,.48,.02,.18,.18,.18]]},
    {name:'莫西干', tufts:[-.27,-.14,0,.14,.27].map((z,i)=>[0,.39,z,.095,.24-Math.abs(i-2)*.037,.12])},
    {name:'蓬蓬卷', tufts:Array.from({length:9},(_,i)=>[Math.sin(i*2.4)*.23,.37+(i%3)*.07,Math.cos(i*2.4)*.23,.20,.18,.20])},
    {name:'长马尾', tufts:[[0,.36,-.05,.31,.19,.32],[0,.44,.27,.13,.12,.15],[0,.31,.49,.17,.13,.28],[0,.19,.66,.13,.13,.21]]}
]
const colors = [['紫罗兰',0xab75f2],['珊瑚红',0xeb625d],['薄荷绿',0x57be9d],['柠檬黄',0xf4c743],['海蓝',0x5daae0]]

function wear(drone, style, color) {
    const previous = drone.getObjectByName('FlightWig')
    if(previous) {
        previous.removeFromParent()
        previous.children[0].geometry.dispose()
        previous.children[0].material.dispose()
    }
    if(style === null) return
    const group = new T.Group(), mesh = new T.SphereGeometry(1,12,8)
    group.name='FlightWig'
    group.userData.style=style
    group.userData.color=color
    const material=new T.MeshStandardMaterial({color:colors[color][1],flatShading:true,roughness:.85})
    for(const [x,y,z,w,h,d] of styles[style].tufts) {
        const tuft = new T.Mesh(mesh,material)
        tuft.position.set(x,y,z);tuft.scale.set(w,h,d);group.add(tuft)
    }
    drone.add(group)
}

export function mountWigs(stage, aircraft, signal) {
    stage.innerHTML = `<h3>飞行器试衣镜</h3><canvas class="wig-mirror" width="520" height="260" aria-label="飞行器试戴预览"></canvas>
        <p role="status" data-wig-name></p><div class="island-game-actions"><button type="button" data-change>换一顶</button><button type="button" data-remove>摘下</button></div>`
    const current=aircraft.getObjectByName('FlightWig')
    let style=current?.userData.style ?? null,color=current?.userData.color ?? 0
    const preview=aircraft.clone(true)
    preview.getObjectByName('FlightWig')?.removeFromParent()
    preview.position.set(0,0,0);preview.rotation.set(0,.3,0)
    const scene=new T.Scene()
    scene.add(preview,new T.HemisphereLight(0xfff5df,0x65979d,2.2))
    const sun=new T.DirectionalLight(0xffeed8,2.4)
    sun.position.set(-2,4,1);scene.add(sun)
    const camera=new T.PerspectiveCamera(32,2,.05,12)
    camera.position.set(1.4,1.15,-2.4)
    camera.lookAt(0,.10,0)
    const canvas=stage.querySelector('canvas')
    const renderer=new T.WebGLRenderer({canvas,alpha:true,antialias:true})
    renderer.setPixelRatio(Math.min(1.6,devicePixelRatio))
    function draw() {
        const w=Math.max(1,canvas.clientWidth),h=Math.max(1,canvas.clientHeight)
        camera.aspect=w/h;camera.updateProjectionMatrix()
        renderer.setSize(w,h,false)
        renderer.render(scene,camera)
    }
    const observer=new ResizeObserver(draw)
    observer.observe(canvas)
    const remove=stage.querySelector('[data-remove]')
    function sync() {
        wear(preview,style,color)
        stage.querySelector('[data-wig-name]').textContent=style===null?'原装机身':colors[color][0]+' · '+styles[style].name
        remove.disabled=style===null
        draw()
    }
    stage.querySelector('[data-change]').onclick=()=>{
        style=style===null ? Math.floor(Math.random()*styles.length) : (style+1+Math.floor(Math.random()*(styles.length-1)))%styles.length
        color=(color+1+Math.floor(Math.random()*(colors.length-1)))%colors.length
        wear(aircraft,style,color);sync()
    }
    remove.onclick=()=>{style=null;wear(aircraft,null,color);sync()}
    signal.addEventListener('abort',()=>{
        observer.disconnect()
        wear(preview,null,color)
        renderer.dispose()
        renderer.forceContextLoss()
    },{once:true})
    sync()
}
