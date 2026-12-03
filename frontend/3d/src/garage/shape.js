import {models} from './store.js'

// Each ring is a horizontal slice from tail to nose with chamfered corners.
function ring(rear,front,width,z,cut){
    const w=width/2
    return [[rear,-w+cut],[rear+cut,-w],[front-cut,-w],[front,-w+cut],
        [front,w-cut],[front-cut,w],[rear+cut,w],[rear,w-cut]].map(([x,y])=>[x,y,z])
}
export function panels(car){
    const m=models[car.model],half=m.length/2, w=m.width
    const sill=ring(-half+.04,half-.04,w*.93,.20,.08)
    const shoulder=ring(-half,half,w,m.belt-.09,.11)
    const deck=ring(-half+.045,half-.08,w*.91,m.belt,.12)
    const windows=ring(m.back,m.windshield,w*.87,m.belt+.002,.06)
    const top=ring(m.rearRoof,m.frontRoof,w*.71,m.top-.035,.055)
    const roof=ring(m.rearRoof+.025,m.frontRoof-.025,w*.70,m.top,.05)
    const faces=[]
    function band(bottom,upper,color){
        for(let i=0;i<8;i++){
            const j=(i+1)%8
            faces.push({points:[bottom[i],bottom[j],upper[j],upper[i]],color})
        }
    }
    band(sill,shoulder,car.body);band(shoulder,deck,car.body)
    faces.push({points:deck,color:car.body})
    band(windows,top,'#304759');band(top,roof,car.roof)
    faces.push({points:roof,color:car.roof})
    return faces
}
