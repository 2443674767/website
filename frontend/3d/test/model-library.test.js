import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as catalog from '../src/model-library/draft.js'

test('generated shapes submit the same metric dimensions as their preview', () => {
    for (const kind of ['ramp', 'box', 'cylinder']) {
        const draft = catalog.readDraft({ kind, width: '0.1', length: '50', height: '1.5' })
        assert.deepEqual(draft, { kind, width: 0.1, length: 50, height: 1.5 })
        assert.deepEqual(Object.fromEntries(catalog.toModelForm('  测试  ', draft)), {
            name: '测试', kind, width: '0.1', length: '50', height: '1.5'
        })
    }
})

test('an empty or out-of-range dimension prevents saving and previewing', () => {
    for (const value of ['', '-1', '0.09', '50.01', 'NaN', 'Infinity']) {
        assert.throws(() => catalog.readDraft({ kind: 'ramp', width: '2', length: value, height: '1' }), /进深/)
    }
})

test('GLB creation submits a file and rejects the wrong type or size', () => {
    const create = file => catalog.readDraft({ kind: 'glb', file })
    const glb = new File(['payload'], '塔楼.GLB')
    const body = catalog.toModelForm('塔楼', create(glb))
    assert.equal(body.get('file').name, '塔楼.GLB')
    assert.equal(body.get('kind'), 'glb')
    assert.equal(body.has('width'), false)
    assert.throws(() => create(null), /选择/)
    assert.throws(() => create(new File(['payload'], '外部.gltf')), /GLB/)
    assert.throws(() => create(new File([], '空.glb')), /空/)
    for (const size of [8_388_609, 499_999_999, 500_000_000]) {
        const file = { name: '大.glb', size }
        assert.equal(create(file).file, file)
    }
    assert.throws(() => create({ name: '太大.glb', size: 500_000_001 }), /500 MB/)
})

test('public and personal filters keep ownership and publication independent', () => {
    const models = [
        { id: 'a', owned: true, public: false }, { id: 'b', owned: true, public: true },
        { id: 'c', owned: false, public: true }
    ]
    assert.deepEqual(catalog.filterModels(models, 'mine').map(m => m.id), ['a', 'b'])
    assert.deepEqual(catalog.filterModels(models, 'public').map(m => m.id), ['b', 'c'])
})
