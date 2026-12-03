// Coordinates in vehicle space. X points towards the headlights, Z points up.
export const models = {
    xingyuan: {name:'吉利星愿', type:'圆润两厢', length:1.83, width:.98, belt:.52, top:.88, back:-.68, rearRoof:-.50, frontRoof:.13, windshield:.53},
    mini: {name:'五菱宏光 MINI', type:'方形微车', length:1.64, width:.91, belt:.54, top:.99, back:-.76, rearRoof:-.67, frontRoof:.24, windshield:.53},
    seal: {name:'比亚迪海豹 06', type:'低趴轿车', length:2.23, width:1.02, belt:.46, top:.77, back:-.88, rearRoof:-.42, frontRoof:.14, windshield:.60},
    modely: {name:'Model Y', type:'溜背 SUV', length:2.12, width:1.07, belt:.55, top:.96, back:-.99, rearRoof:-.41, frontRoof:.06, windshield:.68},
    traveller: {name:'捷途旅行者', type:'方盒子越野', length:2.13, width:1.07, belt:.60, top:1.06, back:-.97, rearRoof:-.90, frontRoof:.25, windshield:.48}
}
const prefix='personal-hub:garage:v1:'
const activeKey=prefix+'active'
const validColor=value=>typeof value==='string' && /^#[0-9a-f]{6}$/i.test(value)
function valid(car){
    return car && Object.hasOwn(models,car.model) && validColor(car.body) && validColor(car.roof)
}
export function carKey(car){return [car.model,car.body,car.roof].join('/')}
export function garage(storage){
    function read(id){
        try{
            const car=JSON.parse(storage.getItem(prefix+id))
            return valid(car) && carKey(car)===id ? car : null
        }catch{return null}
    }
    return {
        list(){
            const cars=[]
            for(let i=0;i<storage.length;i++){
                const key=storage.key(i)
                if(key?.startsWith(prefix) && key!==activeKey){
                    const car=read(key.slice(prefix.length))
                    if(car)cars.push(car)
                }
            }
            return cars.sort((a,b)=>carKey(a).localeCompare(carKey(b)))
        },
        current(){return read(storage.getItem(activeKey))},
        save(car){
            if(!valid(car))throw new Error('车型或颜色无效')
            const id=carKey(car)
            storage.setItem(prefix+id,JSON.stringify(car))
            storage.setItem(activeKey,id)
        },
        select(car){storage.setItem(activeKey,car ? carKey(car) : '')}
    }
}
export function currentCar(){
    try{return garage(window.localStorage).current()}catch{return null}
}
export function observeCar(callback){
    const update=()=>callback(currentCar())
    const storage=event=>{if(event.key===null || event.key===activeKey)update()}
    window.addEventListener('garagechange',update)
    window.addEventListener('storage',storage)
    update()
    return ()=>{
        window.removeEventListener('garagechange',update)
        window.removeEventListener('storage',storage)
    }
}
