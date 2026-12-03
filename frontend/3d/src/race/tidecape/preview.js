import { mountTidecape } from './index.js'
const embedded=document.getElementById('embedded-map')
let modelBytes
if(embedded){
    modelBytes=Uint8Array.from(atob(embedded.textContent.trim()),c=>c.charCodeAt(0)).buffer
    embedded.remove()
}
const game=mountTidecape(document.querySelector('main'),{modelBytes})
game.ready.catch(console.error)
window.addEventListener('pagehide',event=>{if(!event.persisted)game.dispose()})
