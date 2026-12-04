import createModelResolver from '../javascript/modelUrls.js'
import { blogNode as node, blogButton as button } from '../javascript/blogClient.js'
import ProfilePreview from '../javascript/World/Sections/ProfilePreview.js'

const exhibits = [
    {title:'GitHub', href:'https://github.com/2443674767', images:[['projectsGitHubProfile','GitHub 主页']]},
    {title:'2025 年度工作', href:'/work/2025work.html', images:[
        ['projectsWorksAFloor','技术架构与工程实践'], ['projectsWorksBFloor','年度工作职责'], ['projectsWorksCFloor','项目开发记录']
    ]},
    {title:'2026 技术回顾', href:'/work/2026work.html', images:[
        ['projects2026Robotics','智巡平台'], ['projects2026Simulation','仿真平台'],
        ['projects2026AI','工程交付与 AI 协作'], ['projectsLabMapPoster','实验室仿真地图']
    ]}
]

export function showProjectBoards(host, {signal, openFrame}) {
    const tabs = node('nav','flight-project-tabs')
    tabs.setAttribute('aria-label','项目画板')
    const selectors = exhibits.map((project,i) => button(project.title, () => select(i)))
    tabs.append(...selectors)
    const content = node('section', 'flight-project')
    host.append(tabs, content)
    let viewing
    signal.addEventListener('abort', () => viewing?.abort(), {once:true})

    function select(index, slide = 0) {
        viewing?.abort()
        viewing = new AbortController()
        const active = viewing.signal
        const project = exhibits[index]
        const [key, caption] = project.images[slide]
        selectors.forEach((tab, i) => tab.setAttribute('aria-pressed', String(i === index)))
        content.replaceChildren()
        const slides = node('nav','flight-board-slides')
        slides.setAttribute('aria-label',project.title + '画板目录')
        if(project.images.length > 1) {
            project.images.forEach(([, name], i) => {
                const tab = button(name, () => select(index, i))
                tab.setAttribute('aria-pressed', String(slide === i))
                slides.append(tab)
            })
            content.append(slides)
        }
        const toolbar = node('div','flight-board-tools')
        const viewport = node('div','flight-board-viewport')
        viewport.tabIndex = 0
        viewport.setAttribute('role','region')
        viewport.setAttribute('aria-label',caption + '原图')
        const status = node('p','flight-reading-status','正在读取原图…')
        status.setAttribute('role','status')
        const img = node('img')
        img.alt = caption
        img.decoding = 'async'
        viewport.append(img)
        const resolver = createModelResolver(__MODEL_RELEASE_VERSION__, (url, options) => fetch(url, {...options, signal:active}),
            import.meta.env.DEV || location.hostname === 'www.zhangyuan.click')
        const size = button('原始尺寸', () => {
            const full = viewport.classList.toggle('flight-native-image')
            size.setAttribute('aria-pressed', String(full))
            size.textContent = full ? '适应宽度' : '原始尺寸'
        })
        size.setAttribute('aria-pressed','false')
        toolbar.append(size)
        if(index === 0) {
            const play = node('button','board-preview-play')
            const native = node('button','board-preview-native','结束滚动预览')
            play.type = native.type = 'button'
            toolbar.append(play, native)
            const preview = new ProfilePreview(toolbar, viewport, active)
            preview.reset(true)
            play.addEventListener('click', () => {
                viewport.classList.remove('flight-native-image')
                size.textContent = '原始尺寸'
                size.setAttribute('aria-pressed','false')
            })
            size.addEventListener('click', () => preview.reset(true))
            const link = node('a','','访问 GitHub ↗')
            link.href = project.href
            link.target = '_blank'
            link.rel = 'noopener noreferrer'
            toolbar.append(link)
        } else {
            toolbar.append(button('打开年度总结', () => openFrame(project.href,project.title)))
        }
        content.append(toolbar, status, viewport)
        if(key === 'projectsLabMapPoster') {
            const open = button('查看三维地图', async () => {
                open.disabled = true
                status.textContent = '正在加载三维地图…'
                try {
                    const {showLabMap} = await import('./readingLabMap.js')
                    const urls = await resolver(['projectsLabMap'])
                    if(active.aborted) return
                    await showLabMap(content, urls.projectsLabMap, active)
                    if(active.aborted) return
                    status.textContent = ''
                    open.hidden = viewport.hidden = true
                    size.hidden = true
                } catch {
                    if(!active.aborted) status.textContent = '三维地图未能载入，请重试。'
                } finally { open.disabled = false }
            })
            toolbar.append(open)
        }
        function failed() {
            if(active.aborted) return
            status.replaceChildren('原图暂时无法读取。', button('重试', () => select(index, slide)))
        }
        img.addEventListener('load', () => { status.textContent = '' }, {once:true})
        img.addEventListener('error', failed, {once:true})
        resolver([key]).then(urls => { if(!active.aborted) img.src = urls[key] }).catch(failed)
    }
    select(0)
}
