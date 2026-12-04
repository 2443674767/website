import * as THREE from 'three'
import ProfilePreview from './ProfilePreview.js'

// Board positions include the second exhibit’s randomized offset.
export default class BoardViewer
{
    constructor(projects, camera, time)
    {
        const views = projects.flatMap(project => project.boards.items.map((board, index) =>
        {
            const mesh = board.planeMesh
            mesh.updateWorldMatrix(true, false)
            mesh.geometry.computeBoundingBox()
            const bounds = mesh.geometry.boundingBox
            const scale = mesh.getWorldScale(new THREE.Vector3())
            return {
                mesh,
                center: new THREE.Vector3(),
                localCenter: bounds.getCenter(new THREE.Vector3()),
                normal: new THREE.Vector3(0, -1, 0).transformDirection(mesh.matrixWorld),
                width: (bounds.max.x - bounds.min.x) * scale.x,
                height: (bounds.max.z - bounds.min.z) * scale.z,
                entrance: index === 0 ? project.floor.area : null,
                image: board.texture.image,
                profile: project.profileBoard && index === 0,
                name: board.name ?? project.name,
                href: board.href ?? project.link.href
            }
        }))

        const actions = document.querySelector('.board-actions')
        const link = actions.querySelector('a')
        const dialog = document.querySelector('.board-original')
        const viewport = dialog.querySelector('.board-original-image')
        const preview = new ProfilePreview(dialog, viewport)
        let current = null
        actions.querySelector('button').addEventListener('click', () =>
        {
            if(!current) return
            current.image.alt = current.name
            viewport.replaceChildren(current.image)
            preview.reset(current.profile)
            dialog.showModal()
            viewport.scrollTo(0, 0)
        })
        dialog.querySelector('.board-original-close').addEventListener('click', () => dialog.close())
        dialog.addEventListener('close', () =>
        {
            preview.reset(false)
            viewport.replaceChildren()
        })
        for(const surface of [actions, dialog])
        {
            // Keep reading controls separate from the canvas click and driving shortcuts.
            for(const event of ['mousedown', 'mousemove', 'keydown', 'mousewheel'])
                surface.addEventListener(event, e => e.stopPropagation())
        }

        time.on('tick', () =>
        {
            const { x, y } = camera.target
            let best = null
            let nearest = Infinity
            for(const view of views)
            {
                view.mesh.localToWorld(view.center.copy(view.localCenter))
                const area = view.entrance
                if(area && Math.abs(x - area.position.x) <= area.halfExtents.x &&
                           Math.abs(y - area.position.y) <= area.halfExtents.y)
                {
                    best = view
                    break
                }
                const dx = x - view.center.x
                const dy = y - view.center.y
                const forward = dx * view.normal.x + dy * view.normal.y
                const across = dx * view.normal.y - dy * view.normal.x
                // A small margin on the current board prevents flicker between adjacent panels.
                const margin = view === current ? 0.6 : 0
                const distance = Math.hypot(dx, dy) - margin
                if(forward >= -0.6 && forward <= 5 + margin &&
                   Math.abs(across) <= view.width * 0.62 + margin && distance < nearest)
                {
                    nearest = distance
                    best = view
                }
            }
            if(best === current || dialog.open) return
            current = best
            camera.boardView = best
            actions.hidden = !best
            if(best) link.href = best.href
        })
    }
}
