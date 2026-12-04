// Visiting /me renews the world-scoped credential for existing chat sessions.
let restored
export function restoreAccount() {
    restored ??= fetch('/chat/api/me', {credentials:'same-origin', cache:'no-store'}).then(response => {
        if (!response.ok && response.status !== 401) throw new Error('暂时无法读取账号。')
    }).catch(error => { restored = null; throw error })
    return restored
}

export function watchAccountChanges() {
    if (!globalThis.BroadcastChannel) return
    const channel = new BroadcastChannel('/chat/session-changed')
    channel.onmessage = () => location.reload()
}

export function accountControls(container) {
    container.innerHTML = `<div class="build-row"><span data-account-name></span><button type="button" data-session></button></div>
        <form hidden data-login><label>用户名 <input name="username" autocomplete="username" required maxlength="48"></label>
        <label>密码 <input name="password" type="password" autocomplete="current-password"></label>
        <small>新账号请设置密码。已有空密码账号仍可按原方式登录。</small>
        <div class="build-row"><button type="submit" value="login">登录</button><button type="submit" value="register">注册新账号</button></div></form>
        <small role="status" data-account-error></small>`
    const form = container.querySelector('form')
    const session = container.querySelector('[data-session]')
    const message = container.querySelector('[data-account-error]')
    let account = null
    async function change(path, body) {
        for (const control of container.querySelectorAll('button')) control.disabled = true
        message.textContent = ''
        try {
            const response = await fetch('/chat/api/' + path, {method:'POST',credentials:'same-origin',
                headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})
            const result = await response.json()
            if (!response.ok) throw new Error(result.error || result.message || '账号操作失败，请重试。')
            if (globalThis.BroadcastChannel) {
                const channel = new BroadcastChannel('/chat/session-changed')
                channel.postMessage(path === 'logout' ? null : result.id)
                channel.close()
            }
            location.reload()
        } catch (error) {
            message.textContent = error.message
            for (const control of container.querySelectorAll('button')) control.disabled = false
        }
    }
    session.onclick = () => {
        if (account) return change('logout', {})
        form.hidden = !form.hidden
        if (!form.hidden) form.elements.username.focus()
    }
    form.onsubmit = event => {
        event.preventDefault()
        const method = event.submitter?.value || 'login'
        const username = form.elements.username.value.trim()
        const password = form.elements.password.value
        if (method === 'register' && !password) {
            message.textContent = '请设置密码，以便在其他设备安全登录。'
            return
        }
        return change('accounts/' + method, {username,password})
    }
    return value => {
        account = value
        if (account) form.hidden = true
        container.querySelector('[data-account-name]').textContent = account ? account.username : '登录后可建造个人地图'
        session.textContent = account ? '退出账号' : '登录 / 注册'
    }
}
