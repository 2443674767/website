import assert from 'node:assert/strict'
import test from 'node:test'
import groups from '../src/javascript/resourceGroups.js'
import Resources from '../src/javascript/Resources.js'
import { readFile, stat } from 'node:fs/promises'

const files = JSON.parse(await readFile(new URL('../model-files.json', import.meta.url)))

test('group IDs cover every catalog entry and bootstrap excludes distant assets', async () =>
{
    const assets = Object.values(groups).flat()
    assert.deepEqual(new Set(Object.keys(files)), new Set(assets.map(asset => asset.name)))
    for(const asset of assets)
    {
        assert.equal(asset.source, undefined)
        assert.ok((await stat(new URL('../static/' + files[asset.name], import.meta.url))).isFile())
    }
    const first = [...groups.core, ...groups.defaultCar].map(asset => files[asset.name])
    assert.ok(first.every(source => !/projects|information|playground|wigs|konami|cyberTruck|cartoon/.test(source)))
})

test('downloads stay bounded across groups and failed assets can be retried without duplicate work', async () =>
{
    let active = 0
    let peak = 0
    const attempts = new Map()
    const load = async asset =>
    {
        active++
        peak = Math.max(peak, active)
        await new Promise(resolve => setTimeout(resolve, 1))
        active--
        const attempt = (attempts.get(asset.name) || 0) + 1
        attempts.set(asset.name, attempt)
        if(asset.name === groups.projects[0].name && attempt === 1) throw Error('offline')
        assert.equal(asset.source, asset.name + '?attempt=' + attempt)
        return {}
    }
    const batches = []
    const resources = new Resources(load, async names =>
    {
        batches.push(names)
        return Object.fromEntries(names.map(name => [name, name + '?attempt=' + ((attempts.get(name) || 0) + 1)]))
    })
    await Promise.allSettled([resources.loadGroup('projects'), resources.loadGroup('information'), resources.loadGroup('projects')])
    await resources.loadGroup('projects')
    assert.deepEqual(batches, [
        groups.projects.map(asset => asset.name),
        groups.information.map(asset => asset.name),
        [groups.projects[0].name]
    ])
    assert.ok(peak <= 4)
    assert.equal(attempts.get(groups.projects[0].name), 2)
    assert.deepEqual([...attempts].filter(([name, count]) => name !== groups.projects[0].name && count !== 1), [])
})

test('original GitHub and annual work board images are signed with the projects region', () =>
{
    const projectFiles = groups.projects.map(asset => files[asset.name])
    for(const image of ['mygithub.webp', 'slideZ_A.png', 'slideZ_B.png', 'slideZ_C.png'])
    {
        assert.ok(projectFiles.includes('models/projects/threejsJourney/' + image), image)
    }
})
