import './library.css'
import { accountControls, watchAccountChanges } from '../build/account.js'
import { filterModels, modelSize, readDraft, shapeNames, toModelForm } from './draft.js'
import { makePreview } from './preview.js'

import { catalogURL as endpoint, fetchBuildCatalog } from '../build/catalog.js'
const $ = id => document.getElementById(id)
const setAccount = accountControls($('library-account'))
watchAccountChanges()
const editor = $('editor')
const draftView = makePreview($('draft-view'))
const savedView = makePreview($('saved-view'))
const icons = { ramp: '◿', box: '▣', cylinder: '◉', glb: '◇' }
const sizes = ['width', 'length', 'height'].map(name => editor.elements.namedItem(name))
let kind = 'ramp', filter = 'mine', models = [], listReady = false, loading = null

function status(element, message, error = false) {
    element.textContent = message
    element.classList.toggle('error', error)
}

async function request(url, options) {
    let response
    try {
        response = url === endpoint && !options ? await fetchBuildCatalog() : await fetch(url, { cache: 'no-store', ...options })
    } catch {
        throw new Error('连接中断，请检查网络后重试。')
    }
    const data = await response.json().catch(() => null)
    return responseData(response.status, data)
}

function responseData(statusCode, data) {
    if (statusCode < 200 || statusCode >= 300 || !data) {
        const error = new Error(typeof data?.error === 'string' ? data.error : '服务暂时不可用，请稍后重试。')
        error.status = statusCode
        throw error
    }
    return data
}

function currentDraft() {
    return readDraft({ kind, ...Object.fromEntries(sizes.map(input => [input.name, input.value])), file: $('file').files[0] })
}

function updatePreview() {
    $('preview-kind').textContent = shapeNames[kind]
    $('reset').hidden = kind === 'glb'
    $('preview-size').textContent = ''
    if (kind === 'glb' && !$('file').files.length) {
        draftView.clear('选择 GLB 文件，保存后可在收藏中预览。')
        return
    }
    try {
        const draft = currentDraft()
        if (kind === 'glb') {
            draftView.clear('保存后即可预览这个文件。')
            $('preview-size').textContent = draft.file.name
            return
        }
        $('preview-size').textContent = modelSize(draft)
        draftView.show(draft)
    } catch (error) {
        draftView.clear(error.message)
    }
}

function markSelection(group, attribute, value) {
    for (const button of group.querySelectorAll('button')) {
        button.setAttribute('aria-pressed', String(button.dataset[attribute] === value))
    }
}

$('kinds').addEventListener('click', event => {
    const button = event.target.closest('[data-kind]')
    if (!button) return
    kind = button.dataset.kind
    markSelection($('kinds'), 'kind', kind)
    $('parameters').hidden = kind === 'glb'
    $('upload').hidden = kind !== 'glb'
    for (const input of sizes) input.disabled = kind === 'glb'
    $('file').disabled = kind !== 'glb'
    status($('edit-status'), '')
    updatePreview()
})
for (const input of sizes) input.addEventListener('input', updatePreview)
$('file').addEventListener('change', () => {
    const file = $('file').files[0]
    if (file && !$('model-name').value.trim()) $('model-name').value = file.name.replace(/\.glb$/i, '')
    updatePreview()
})
$('reset').addEventListener('click', draftView.reset)

function selectFilter(value) {
    filter = value
    markSelection($('filters'), 'filter', filter)
    renderModels()
}
$('filters').addEventListener('click', event => {
    const button = event.target.closest('[data-filter]')
    if (button) selectFilter(button.dataset.filter)
})

function element(tag, className, text) {
    const node = document.createElement(tag)
    node.className = className
    node.textContent = text
    return node
}

function inspect(model) {
    $('inspect-name').textContent = model.name
    $('inspect-kind').textContent = shapeNames[model.kind]
    $('inspect-size').textContent = modelSize(model)
    $('inspect').showModal()
    savedView.show(model)
}
$('close-inspect').addEventListener('click', () => $('inspect').close())
$('inspect').addEventListener('close', () => savedView.clear())

function renderModels() {
    const list = $('models')
    list.replaceChildren()
    if (!listReady) return
    const visible = filterModels(models, filter)
    status($('list-status'), visible.length ? '' : filter === 'mine'
        ? '你还没有保存模型。在上方新建一个斜坡、方块或圆柱，也可以上传 GLB 文件。'
        : '目前还没有公开模型。你可以从「我的模型」中公开一个作品。')
    for (const model of visible) {
        const card = element('article', 'model', '')
        const icon = element('span', 'model-icon', icons[model.kind] || '◇')
        icon.setAttribute('aria-hidden', 'true')
        const details = element('div', '', '')
        const meta = [shapeNames[model.kind], modelSize(model), model.public ? '公开' : '仅自己可见']
        details.append(element('h3', '', model.name), element('p', 'model-meta', meta.filter(Boolean).join(' · ')))
        const actions = element('div', 'model-actions', '')
        const view = element('button', '', '预览')
        view.type = 'button'
        view.onclick = () => inspect(model)
        actions.append(view)
        const feedback = element('p', 'feedback', '')
        feedback.setAttribute('role', 'status')
        if (model.owned) {
            const publish = element('button', '', model.public ? '取消公开' : '公开模型')
            publish.type = 'button'
            publish.onclick = async () => {
                publish.disabled = true
                status(feedback, '正在更新…')
                try {
                    const updated = await request(endpoint + '/' + encodeURIComponent(model.id), {
                        method: 'PATCH', headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ public: !model.public })
                    })
                    models = models.map(item => item.id === updated.id ? updated : item)
                    renderModels()
                    status($('list-status'), updated.public ? '「' + updated.name + '」已公开。' : '「' + updated.name + '」已设为仅自己可见。')
                    const nextCard = Array.from(list.children).find(item => item.dataset.id === String(updated.id))
                    const focusTarget = nextCard?.querySelector('.model-actions button:last-child') || $('filters').querySelector('[aria-pressed="true"]')
                    focusTarget.focus({ preventScroll: true })
                } catch (error) {
                    status(feedback, error.message + ' 可再次点击重试。', true)
                    publish.disabled = false
                }
            }
            actions.append(publish)
        }
        card.dataset.id = model.id
        card.append(icon, details, actions, feedback)
        list.append(card)
    }
}

function loadModels() {
    if (loading) return loading
    $('retry-list').hidden = true
    status($('list-status'), '正在读取模型…')
    loading = request(endpoint).then(data => {
        if (!Array.isArray(data.models)) throw new Error('未能读取模型列表。')
        setAccount(data.account)
        $('save').disabled = !data.account
        if (!data.account && !listReady) selectFilter('public')
        if (!data.account) status($('edit-status'), '登录账号后即可保存模型。')
        models = data.models
        listReady = true
        renderModels()
        return true
    }).catch(error => {
        status($('list-status'), error.message, true)
        $('retry-list').hidden = false
        return false
    }).finally(() => { loading = null })
    return loading
}
$('retry-list').onclick = loadModels

function uploadFile(body) {
    return new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest()
        const feedback = $('edit-status')
        status(feedback, '正在上传 0%…')
        xhr.upload.onprogress = event => {
            if (event.lengthComputable && event.loaded < event.total) {
                status(feedback, '正在上传 ' + Math.floor(100 * event.loaded / event.total) + '%…')
            }
        }
        xhr.upload.onload = () => status(feedback, '上传完成，正在校验模型…')
        xhr.onerror = () => reject(new Error('连接中断，请检查网络后重试。'))
        xhr.onload = () => {
            try { resolve(responseData(xhr.status, xhr.response)) }
            catch (error) { reject(error) }
        }
        xhr.open('POST', endpoint)
        xhr.responseType = 'json'
        xhr.send(body)
    })
}

async function saveModel(body) {
    const send = body.has('file')
        ? () => uploadFile(body)
        : () => request(endpoint, { method: 'POST', body })
    try {
        return await send()
    } catch (error) {
        if (error.status !== 428 || !await loadModels()) throw error
        return send()
    }
}

editor.addEventListener('submit', async event => {
    event.preventDefault()
    if ($('save').disabled) return
    try {
        const body = toModelForm($('model-name').value, currentDraft())
        $('save').disabled = true
        status($('edit-status'), '正在保存…')
        if (!listReady && !await loadModels()) throw new Error('暂时无法读取模型库，请重试保存。')
        const model = await saveModel(body)
        models = [model, ...models.filter(item => item.id !== model.id)]
        selectFilter('mine')
        status($('edit-status'), '「' + model.name + '」已保存，可返回地图摆放。')
    } catch (error) {
        status($('edit-status'), error.message, true)
    } finally {
        $('save').disabled = false
    }
})

updatePreview()
loadModels()
