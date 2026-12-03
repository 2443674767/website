export function mapChatURL(nickname)
{
    if(!nickname)
    {
        try { nickname = localStorage.getItem('personal-hub-map-nickname') } catch {}
    }
    return nickname ? '/chat/#' + new URLSearchParams({ map_nickname: nickname }) : '/chat/'
}

export default class MapNickname
{
    constructor(world)
    {
        this.cars = world.sharedCars
        const chat = world.mapChat
        this.chatLink = document.querySelector('.site-chat')
        this.button = document.createElement('button')
        this.button.type = 'button'
        this.button.className = 'map-nickname-open'
        this.button.textContent = '改名'
        this.button.setAttribute('aria-haspopup', 'dialog')
        chat.toolbar.append(this.button)

        this.dialog = document.createElement('dialog')
        this.dialog.className = 'map-nickname-dialog'
        const form = document.createElement('form')
        const label = document.createElement('label')
        label.htmlFor = 'map-player-nickname'
        label.textContent = '我的地图昵称'
        this.dialog.setAttribute('aria-labelledby', 'map-nickname-title')
        label.id = 'map-nickname-title'
        this.input = document.createElement('input')
        this.input.id = label.htmlFor
        this.input.name = 'nickname'
        this.input.autocomplete = 'nickname'
        this.input.enterKeyHint = 'done'
        this.input.required = true
        this.compositionEnded = -Infinity
        this.input.addEventListener('compositionstart', () => { this.composing = true })
        this.input.addEventListener('compositionend', () =>
        {
            this.composing = false
            this.compositionEnded = performance.now()
        })
        this.input.addEventListener('keydown', event =>
        {
            if(event.key === 'Enter' && !event.isComposing && performance.now() - this.compositionEnded <= 45)
                event.preventDefault()
        })
        const controls = document.createElement('div')
        const cancel = document.createElement('button')
        cancel.type = 'button'
        cancel.textContent = '取消'
        cancel.onclick = () => this.dialog.close()
        this.save = document.createElement('button')
        this.save.type = 'submit'
        this.save.textContent = '保存昵称'
        controls.append(cancel, this.save)
        this.status = document.createElement('p')
        this.status.setAttribute('role', 'status')
        form.append(label, this.input, this.status, controls)
        this.dialog.append(form)
        chat.root.append(this.dialog)
        this.button.onclick = () =>
        {
            chat.releaseDriving()
            this.input.value = this.cars.profile?.name || ''
            this.status.textContent = ''
            this.dialog.showModal()
            this.input.focus({ preventScroll: true })
            this.input.select()
        }
        this.dialog.onclose = () => this.button.blur()
        form.onsubmit = event =>
        {
            event.preventDefault()
            if(!this.composing) this.submit()
        }
        this.update(this.cars.profile)
    }

    update(profile)
    {
        if(this.chatLink) this.chatLink.href = mapChatURL(profile?.name)
        this.button.disabled = !profile || Boolean(this.saving)
        this.button.title = profile ? '修改地图昵称 · ' + profile.name : '正在连接地图'
    }

    async submit()
    {
        if(this.saving) return
        const name = this.input.value.trim()
        if(!name || Array.from(name).length > 24 || /\p{Cc}/u.test(this.input.value))
        {
            this.status.textContent = '昵称需为 1 至 24 个字符，不能含控制字符'
            return
        }
        this.saving = true
        this.button.disabled = this.save.disabled = this.input.disabled = true
        this.status.textContent = '正在保存…'
        try
        {
            await this.cars.setNickname(name)
            if(this.dialog.open) this.dialog.close()
        }
        catch(error) { this.status.textContent = error.message || '昵称保存失败，请重试' }
        finally
        {
            this.saving = false
            this.save.disabled = this.input.disabled = false
            this.update(this.cars.profile)
        }
    }
}
