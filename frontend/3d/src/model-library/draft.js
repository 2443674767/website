export const shapeNames = { ramp: '斜坡', box: '方块', cylinder: '圆柱', glb: 'GLB 模型' }
const dimensions = { width: '宽度', length: '进深', height: '高度' }

export function readDraft({ kind, width, length, height, file }) {
    if (kind === 'glb') {
        if (!file) throw new Error('请选择 GLB 文件。')
        if (!/\.glb$/i.test(file.name)) throw new Error('请选择扩展名为 .glb 的 GLB 文件。')
        if (!file.size) throw new Error('文件为空，请重新选择。')
        if (file.size > 8 * 1024 * 1024) throw new Error('文件超过 8 MiB，请缩小模型后重试。')
        return { kind, file }
    }
    if (!Object.hasOwn(shapeNames, kind)) throw new Error('请选择模型类型。')
    const draft = { kind, width: Number(width), length: Number(length), height: Number(height) }
    for (const [key, label] of Object.entries(dimensions)) {
        if (!Number.isFinite(draft[key]) || draft[key] < 0.1 || draft[key] > 50) {
            throw new Error(label + '请输入 0.1 到 50 之间的数值。')
        }
    }
    return draft
}

export function toModelForm(name, draft) {
    const title = name.trim()
    if (!title || Array.from(title).length > 48) throw new Error('模型名称需填写 1 至 48 个字。')
    const form = new FormData()
    form.set('name', title)
    for (const [key, value] of Object.entries(draft)) form.set(key, value)
    return form
}

export function filterModels(models, filter) {
    return models.filter(model => filter === 'mine' ? model.owned : model.public)
}

export function modelSize(model) {
    const values = [model.width, model.length, model.height]
    return values.every(value => Number.isFinite(value) && value > 0)
        ? values.map(value => Number(value.toFixed(2))).join(' × ') + ' m' : ''
}
