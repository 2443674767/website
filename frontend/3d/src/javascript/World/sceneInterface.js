// Shared by the in-world displays. Keep the canvas and sRGB mesh colours aligned.
export const finish = {
    white: '#fafbfd', fog: '#e4ecf6', silver: '#bdcad9', edge: '#93a4b7',
    ink: '#202933', secondary: '#485969', blue: '#0066cc', ice: '#a7d3ff'
}

export const labelFont = (size, weight = 600) =>
    `${weight} ${size}px -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif`

export function panel(ctx, x, y, width, height, radius, fill)
{
    ctx.fillStyle = fill
    if(!ctx.roundRect)
    {
        ctx.fillRect(x, y, width, height)
        return
    }
    ctx.beginPath()
    ctx.roundRect(x, y, width, height, radius)
    ctx.fill()
}
