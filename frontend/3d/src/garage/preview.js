import {panels} from './shape.js'
import {models} from './store.js'

export function drawPreview(canvas,car){
    const ctx=canvas.getContext('2d')
    ctx.clearRect(0,0,canvas.width,canvas.height)
    const project=([x,y,z])=>[240+(x*.90+y*.48)*130,166+(x*.22-y*.39-z)*110]
    const m=models[car.model], half=m.length/2
    const faces=panels(car)
    for(const side of [-1,1]){
        const y=side*m.width*.28
        faces.push({color:'#fff0ba',points:[
            [half,y-.09,m.belt-.16],[half,y+.09,m.belt-.16],
            [half,y+.09,m.belt-.095],[half,y-.09,m.belt-.095]]})
    }
    const parts=faces.map(({points,color})=>{
        const depth=points.reduce((sum,[x,y,z])=>sum+x*.48-y*.90+z*.45,0)/points.length
        return {depth,draw(){
            ctx.beginPath()
            points.forEach((p,i)=>{const xy=project(p);if(i)ctx.lineTo(...xy);else ctx.moveTo(...xy)})
            ctx.closePath();ctx.fillStyle=color;ctx.fill()
            ctx.strokeStyle='rgba(25,40,50,.14)';ctx.lineWidth=1;ctx.stroke()
        }}
    })
    for(const x of [-.48,.63])for(const side of [-1,1]){
        const y=side*m.width/2,[cx,cy]=project([x,y,.22])
        parts.push({depth:x*.48-y*.90+.18,draw(){
            for(const [size,color] of [[.23,'#203139'],[.12,'#b0bec4'],[.047,'#475960']]){
                ctx.beginPath();ctx.ellipse(cx,cy,size*103,size*129,-.13,0,Math.PI*2)
                ctx.fillStyle=color;ctx.fill()
            }
        }})
    }
    ctx.beginPath();ctx.ellipse(240,169,148,18,.12,0,Math.PI*2)
    ctx.fillStyle='#c6d4d2';ctx.fill()
    for(const part of parts.sort((a,b)=>a.depth-b.depth))part.draw()
}
