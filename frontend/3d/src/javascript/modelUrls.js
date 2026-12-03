// A development server may point at a release other than the local checkout.
export default function createModelResolver(version, fetcher = fetch, proxyObjects = false)
{
    let activeRelease

    async function fetchJson(url)
    {
        const response = await fetcher(url, { cache: 'no-store', headers: { Accept: 'application/json' } })
        if(!response.ok) throw new Error('模型接口暂不可用：' + response.status)
        return response.json()
    }

    return async names =>
    {
        if(!version && !activeRelease)
        {
            activeRelease = fetchJson('/api/assets').then(data =>
            {
                if(!data.version) throw new Error('无法获取当前发布版本')
                return data.version
            }).catch(error =>
            {
                activeRelease = undefined
                throw error
            })
        }
        const release = version || await activeRelease
        const query = new URLSearchParams(names.map(name => ['name', name]))
        const { urls } = await fetchJson('/api/releases/' + encodeURIComponent(release) + '/models?' + query)
        const sources = {}
        for(const name of names)
        {
            if(typeof urls?.[name] !== 'string') throw new Error('模型接口缺少资源：' + name)
            const url = new URL(urls[name])
            if(url.origin !== 'https://zhangyuan.click' || !url.pathname.startsWith('/website/') || url.username || url.password)
            {
                throw new Error('模型地址无效：' + name)
            }
            sources[name] = proxyObjects ? url.pathname + url.search : url.href
        }
        return sources
    }
}
