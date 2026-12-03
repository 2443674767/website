import {models,observeCar} from '../garage/store.js'

// Sample a closed Bézier circuit by arc length so distance markers and cars agree.
const path = document.createElementNS('http://www.w3.org/2000/svg','path')
path.setAttribute('d','M 425 448 C 310 448 268 440 210 407 C 138 367 65 322 91 251 C 112 197 175 222 223 181 C 270 140 239 92 309 89 C 420 80 463 166 535 156 C 627 143 669 67 748 105 C 825 144 825 221 766 257 C 711 293 658 267 622 309 C 578 361 664 409 576 439 C 538 451 481 448 425 448 Z')
const length = path.getTotalLength()
const samples = Array.from({length:1200},(_,i)=>{
    const p = path.getPointAtLength(length*i/1200)
    const q = path.getPointAtLength(length*((i+1)%1200)/1200)
    return {x:p.x,y:p.y,a:Math.atan2(q.y-p.y,q.x-p.x)}
})
function point(fraction, offset=0){
    const p=samples[Math.floor(((fraction%1+1)%1)*1200)%1200]
    return {x:p.x-Math.sin(p.a)*offset,y:p.y+Math.cos(p.a)*offset,a:p.a}
}
const colors=['#fe875a','#54d8ff','#df9fff','#ffd457','#95f587','#fa97b0','#fbfbf3','#69b1ef']
export function carColor(id){return colors[(id-1)%colors.length]}
export function circuit(canvas){
    let custom
    observeCar(car=>{custom=car})
    const ctx=canvas.getContext('2d')
    const background=document.createElement('canvas')
    background.width=900; background.height=560
    const g=background.getContext('2d')
    let lastLine=''
    function terrain(line){
        g.fillStyle='#aec4b9';g.fillRect(0,0,900,560)
        for(let i=0;i<300;i++){
            const x=(i*709)%902,y=(i*i*47+31*i)%563
            g.fillStyle=i%3?'#a4bcb1':'#bad0c1';g.beginPath();g.arc(x,y,3+i%7,0,7);g.fill()
        }
        const track=new Path2D(path.getAttribute('d'))
        for(const [width,color,dash] of [[85,'#899c97',[]],[76,'#f2f5f7',[]],[76,'#789fc4',[12,12]],[68,'#394554',[]]]){
            g.lineWidth=width;g.strokeStyle=color;g.setLineDash(dash);g.stroke(track)
        }
        for(const offset of [-10,10]){
            g.beginPath();samples.forEach((_,i)=>{const p=point(i/1200,offset);g.lineTo(p.x,p.y)})
            g.closePath();g.lineWidth=1;g.strokeStyle='#becbd3';g.setLineDash([8,9]);g.stroke()
        }
        g.setLineDash([])
        for(let i=0;i<72;i++){
            const p=point((i+.5)/72,(1-line[Math.floor(i/12)])*20)
            g.save();g.translate(p.x,p.y);g.rotate(p.a);g.strokeStyle='#a5f487';g.lineWidth=3
            g.beginPath();g.moveTo(-4,-4);g.lineTo(1,0);g.lineTo(-4,4);g.stroke();g.restore()
        }
        for(let i=0;i<8;i++)for(let j=0;j<2;j++){
            g.fillStyle=(i+j)%2?'#263a32':'#fff7df';g.fillRect(417+j*8,416+i*8,8,8)
        }
        g.fillStyle='#314d50';g.textAlign='center';g.font='bold 31px system-ui';g.fillText('青湾环线',425,285)
    }
    return (state,elapsed)=>{
        const line=state?.line??[1,0,2,0,1,2]
        if(lastLine!==line.join()){terrain(line);lastLine=line.join()}
        ctx.drawImage(background,0,0)
        for(const p of [...(state?.drivers??[])].sort((a,b)=>Number(a.id===state.me)-Number(b.id===state.me))){
            const sector=Math.floor(p.distance/(state.lap/line.length))
            const speed=p.lane===line[sector%line.length]?28:13
            const distance=Math.min(state.lap*state.laps,p.distance+speed*elapsed)
            const pos=point(distance/state.lap,(1-p.lane)*20)
            ctx.save();ctx.translate(pos.x,pos.y);ctx.rotate(pos.a)
            if(p.id===state.me && custom){
                const m=models[custom.model], scale=10
                ctx.fillStyle=custom.body;ctx.strokeStyle='#fff';ctx.lineWidth=1.6
                ctx.beginPath();ctx.roundRect(-m.length*scale/2,-m.width*scale/2,m.length*scale,m.width*scale,m.type==='方盒子越野'?1:3)
                ctx.fill();ctx.stroke()
                ctx.fillStyle='#314857';ctx.fillRect(m.back*scale,-m.width*4,(m.windshield-m.back)*scale,m.width*8)
                ctx.fillStyle=custom.roof;ctx.fillRect(m.rearRoof*scale,-m.width*3.2,(m.frontRoof-m.rearRoof)*scale,m.width*6.4)
                ctx.restore();continue
            }
            ctx.fillStyle=carColor(p.id);ctx.strokeStyle=p.id===state.me?'#fff':'#24372d';ctx.lineWidth=2
            ctx.beginPath();ctx.roundRect(-10,-5,20,10,3);ctx.fill();ctx.stroke()
            ctx.fillStyle='#243a38';ctx.fillRect(1,-4,4,8);ctx.restore()
        }
    }
}
