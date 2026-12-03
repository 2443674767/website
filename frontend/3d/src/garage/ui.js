import {models,garage,carKey} from './store.js'
import {drawPreview} from './preview.js'
import css from './ui.css?inline'

export function openGarage(){
    const host=document.createElement('div')
    const root=host.attachShadow({mode:'open'})
    root.innerHTML='<style>'+css+'</style>'+ `
        <dialog aria-labelledby="title"><div class="heading"><h2 id="title">我的车库</h2><button class="close" aria-label="关闭车库">×</button></div>
        <canvas width="480" height="218" aria-label="车辆配色预览"></canvas>
        <label>车型<select id="model" aria-label="车型"></select></label>
        <div class="paint"><label>车身色<input type="color" id="body"></label><label>车顶色<input type="color" id="roof"></label></div>
        <label>已收藏的搭配<select id="saved" aria-label="已收藏的搭配"></select></label>
        <p role="status">搭配保存在此浏览器，首页和赛车场共用。</p>
        <div class="actions"><button class="stock">使用原车</button><button class="save">保存并使用</button></div></dialog>`
    const $=selector=>root.querySelector(selector)
    const dialog=$('dialog'),model=$('#model'),saved=$('#saved')
    const paint=()=>({model:model.value,body:$('#body').value,roof:$('#roof').value})
    const preview=()=>drawPreview($('canvas'),paint())
    function fill(car){
        model.value=car.model;$('#body').value=car.body;$('#roof').value=car.roof
        preview()
    }
    for(const [key,m] of Object.entries(models))model.add(new Option(m.name+' · '+m.type,key))
    saved.add(new Option('选择已收藏的搭配',''))
    let cars=[],current
    try{
        const db=garage(window.localStorage)
        cars=db.list();current=db.current()
    }catch{}
    for(const car of cars)saved.add(new Option(models[car.model].name+'　'+car.body+' / '+car.roof,carKey(car)))
    saved.disabled=!cars.length
    fill(current||{model:'xingyuan',body:'#70bf9f',roof:'#faf4de'})
    saved.value=current?carKey(current):''
    saved.onchange=()=>{const car=cars.find(c=>carKey(c)===saved.value);if(car)fill(car)}
    for(const input of [model,$('#body'),$('#roof')])input.oninput=()=>{saved.value='';preview()}
    function apply(custom){
        try{
            const db=garage(window.localStorage)
            if(custom)db.save(paint());else db.select(null)
            window.dispatchEvent(new Event('garagechange'))
            dialog.close()
        }catch{$('[role=status]').textContent='浏览器未能保存搭配，请允许本站使用本地存储后重试。'}
    }
    $('.save').onclick=()=>apply(true);$('.stock').onclick=()=>apply(false)
    $('.close').onclick=()=>dialog.close()
    for(const event of ['keydown','keyup','wheel'])dialog.addEventListener(event,e=>e.stopPropagation())
    dialog.addEventListener('close',()=>host.remove(),{once:true})
    document.body.append(host);dialog.showModal()
}
