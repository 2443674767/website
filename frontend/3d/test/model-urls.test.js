import test from 'node:test'
import assert from 'node:assert/strict'
import createModelResolver from '../src/javascript/modelUrls.js'

test('groups request their IDs using the release built into the client', async () =>
{
    const requests = []
    const sign = createModelResolver('0.0.3', async (url, options) =>
    {
        requests.push([String(url), options.cache])
        return Response.json({ urls: { wheel: 'https://zhangyuan.click/website/opaque?token=a%2Fb', frame: 'https://zhangyuan.click/website/opaque2?token=c' } })
    })
    const urls = await sign(['wheel', 'frame'])
    assert.deepEqual(requests, [['/api/releases/0.0.3/models?name=wheel&name=frame', 'no-store']])
    assert.equal(urls.wheel, 'https://zhangyuan.click/website/opaque?token=a%2Fb')
})

test('dev retries active-release discovery, then shares the active version and proxies signed object paths', async () =>
{
    let listings = 0
    const sign = createModelResolver('', async url =>
    {
        if(url === '/api/assets')
        {
            listings++
            return listings === 1 ? new Response(null, { status: 503 }) : Response.json({ version: 'remote' })
        }
        assert.match(String(url), /^\/api\/releases\/remote\/models\?name=/)
        const id = new URL(String(url), 'http://localhost').searchParams.get('name')
        return Response.json({ urls: { [id]: 'https://zhangyuan.click/website/opaque?sig=a%2Fb&v=1' } })
    }, true)
    await assert.rejects(sign(['a']))
    const [a,b] = await Promise.all([sign(['a']), sign(['b'])])
    assert.equal(a.a, '/website/opaque?sig=a%2Fb&v=1')
    assert.equal(b.b, a.a)
    assert.equal(listings, 2)
})
