const pinSpacing = .23
const pinRows = () => Array.from({length:4}, (_,row) => Array.from({length:row+1}, (_,i) => ({
    x:(i-row/2)*pinSpacing, z:.77+row*.045, down:false
}))).flat()

export function mountBowling(stage, signal) {
    stage.innerHTML = `<div class="island-game-heading"><h3>云端球道</h3><span>剩余 <b data-pin-count>10</b> 瓶</span></div>
        <canvas class="bowling-lane" width="640" height="380" aria-label="保龄球道、球和十个球瓶"></canvas>
        <label class="island-aim">瞄准位置<input type="range" min="-100" max="100" step="4" value="0"></label>
        <div class="island-game-actions"><button type="button" data-roll>投球</button><button type="button" data-reset>重新摆瓶</button></div>
        <p role="status">拖动滑块或用方向键瞄准，按回车投球。</p>`
    const canvas = stage.querySelector('canvas'), ctx = canvas.getContext('2d')
    const aim = stage.querySelector('input'), roll = stage.querySelector('[data-roll]')
    const status = stage.querySelector('[role=status]'), count = stage.querySelector('[data-pin-count]')
    let pins = pinRows(), ball = 0, rolling = false, animation = 0, shots = 0
    const point = (x,z) => ({x:320+x*(279-166*z), y:351-z*270})
    function shape(points,fill) {
        ctx.fillStyle = fill
        ctx.beginPath()
        for(const [i,p] of points.entries()) i ? ctx.lineTo(p.x,p.y) : ctx.moveTo(p.x,p.y)
        ctx.closePath(); ctx.fill()
    }
    function draw() {
        ctx.fillStyle='#183638'; ctx.fillRect(0,0,640,380)
        for(let i=0;i<15;i++) {
            const a=-1+2*i/15,b=a+2/15
            shape([point(a,0),point(a,1),point(b,1),point(b,0)],i%2?'#e9bc7e':'#f2c98b')
        }
        for(const side of [-1,1]) {
            shape([point(side,0),point(side,1),point(side*1.08,1),point(side*1.08,0)],'#657e70')
            shape([point(side*1.08,0),point(side*1.08,1),point(side*1.10,1),point(side*1.10,0)],'#bbd8bd')
        }
        for(let i=-3;i<=3;i++) {
            const {x,y} = point(i*.18,.47-Math.abs(i)*.028)
            shape([{x,y:y-4},{x:x+3,y:y+3},{x:x-3,y:y+3}],'#927554')
        }
        for(const p of pins.slice().reverse()) {
            const {x,y} = point(p.x,p.z)
            ctx.save();ctx.translate(x,y)
            if(p.down) {ctx.rotate(p.x<0?-1.3:1.3);ctx.globalAlpha=.38}
            ctx.fillStyle='#fffbec'; ctx.beginPath()
            ctx.moveTo(-5,0);ctx.bezierCurveTo(-12,-8,-5,-12,-3,-19)
            ctx.bezierCurveTo(-1,-22,-6,-24,-4,-29)
            ctx.bezierCurveTo(-2,-34,4,-32,4,-29)
            ctx.bezierCurveTo(6,-24,1,-22,3,-19)
            ctx.bezierCurveTo(5,-12,12,-8,5,0);ctx.closePath();ctx.fill()
            ctx.fillStyle='#c55447';ctx.fillRect(-3.5,-21,7,3)
            ctx.restore()
        }
        const bx = Number(aim.value)/100
        const p = point(bx,ball),r=18-ball*9
        if(!rolling) {
            const target=point(bx,.68)
            ctx.beginPath();ctx.setLineDash([5,8]);ctx.moveTo(p.x,p.y);ctx.lineTo(target.x,target.y)
            ctx.strokeStyle='#655746';ctx.lineWidth=2;ctx.stroke();ctx.setLineDash([])
        }
        const gradient=ctx.createRadialGradient(p.x-r*.35,p.y-r*1.5,1,p.x,p.y-r,r)
        gradient.addColorStop(0,'#aadecb');gradient.addColorStop(.45,'#367e80');gradient.addColorStop(1,'#213f52')
        ctx.fillStyle=gradient;ctx.beginPath();ctx.arc(p.x,p.y-r,r,0,Math.PI*2);ctx.fill()
    }
    function reset() {
        cancelAnimationFrame(animation)
        pins=pinRows();ball=0;shots=0;rolling=false
        count.textContent='10';aim.disabled=roll.disabled=false
        status.textContent='十个球瓶已就位';draw()
    }
    function launch() {
        if(roll.disabled) return
        const before = pins.filter(p=>!p.down).length, x=Number(aim.value)/100
        const start=performance.now(), hits=[]
        rolling=aim.disabled=roll.disabled=true;shots++
        status.textContent='第 '+shots+' 球'
        function step(time) {
            ball=Math.min(1,(time-start)/780)
            for(const p of pins) {
                if(p.down || ball<p.z) continue
                const struck=Math.abs(p.x-x)<.14 || hits.some(q=>p.z>q.z && p.z-q.z<.05 && Math.abs(p.x-q.x)<.13)
                if(struck){p.down=true;hits.push(p)}
            }
            draw()
            if(ball<1) {animation=requestAnimationFrame(step);return}
            const left=pins.filter(p=>!p.down).length
            count.textContent=String(left)
            status.textContent=!left ? (shots===1?'全中！':'全部击倒！') : '本球击倒 '+(before-left)+' 瓶，还剩 '+left+' 瓶'
            if(!left || shots===2) status.textContent+=' · 可重新摆瓶'
            ball=0;rolling=false;aim.disabled=roll.disabled=!left || shots===2
            draw()
        }
        animation=requestAnimationFrame(step)
    }
    signal.addEventListener('abort',()=>cancelAnimationFrame(animation),{once:true})
    roll.onclick=launch
    aim.oninput=draw
    aim.onkeydown=event=>{if(event.key==='Enter'){event.preventDefault();launch()}}
    stage.querySelector('[data-reset]').onclick=reset
    draw()
}
