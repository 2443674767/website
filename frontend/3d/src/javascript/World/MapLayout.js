// Section origins and streaming bounds in the same X/Y plane as the car chassis.
export const places = {
    intro: { label: '起点广场', x: 0, y: 0 },
    requirements: { label: '需求书架', x: -4.2, y: 8.6 },
    arcade: { label: '小游戏厅', x: -6.5, y: -16 },
    chat: { label: '聊天室', x: 6.4, y: -34.8 },
    blog: { label: '博客书屋', x: 29, y: -7 },
    mountain: { label: '山地越野', x: -9, y: -24 },
    crossroads: { label: '中央广场', x: 0, y: -30 },
    playground: { label: '保龄球场', x: -38, y: -34, bounds: [-57, -19, -53, -9] },
    information: { label: '长城联系展区', x: 1.2, y: -55, bounds: [-13, 31, -74, -43] },
    projects: { label: '项目画板', x: 30, y: -30, bounds: [15, 92, -43, -17] },
    wigs: { label: '北部彩蛋', x: 0, y: 80, bounds: [-3, 3, 77, 83] },
    konami: { label: '西南彩蛋', x: -56, y: -100, bounds: [-63, -49, -103, -97] }
}

export function mapProjection(width, height, expanded, vehicles)
{
    const padding = Math.min(expanded ? 22 : 7, width / 4, height / 4)
    let left = places.playground.bounds[0], right = places.projects.bounds[1]
    let bottom = expanded ? places.konami.bounds[2] : places.information.bounds[2]
    let top = expanded ? places.wigs.bounds[3] : 9
    for(const { x, y } of vehicles)
    {
        left = Math.min(left, x)
        right = Math.max(right, x)
        bottom = Math.min(bottom, y)
        top = Math.max(top, y)
    }
    const scale = Math.min((width - padding * 2) / (right - left), (height - padding * 2) / (top - bottom))
    const originX = width / 2 - (left + right) / 2 * scale
    const originY = height / 2 + (top + bottom) / 2 * scale
    return { scale, x: coordinate => originX + coordinate * scale, y: coordinate => originY - coordinate * scale }
}
