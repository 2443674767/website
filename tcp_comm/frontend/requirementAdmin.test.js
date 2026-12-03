import test from 'node:test'
import assert from 'node:assert/strict'
import { runRequirementApproval } from './src/requirementAdmin.js'

test('only a standalone approval command sends a credentialed approval', async t => {
  const calls = []
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    calls.push({path, options})
    return Response.json({id: 12}, {status:201})
  })
  assert.equal(await runRequirementApproval('有人对我说开始开发 #3'), null)
  assert.equal(calls.length, 0)
  assert.match(await runRequirementApproval('开始开发 ＃3 摄像机应缓慢移动'), /#3/)
  assert.equal(calls.length, 1)
  assert.equal(calls[0].path, '/api/blog/admin/ai/requirements/3/approve')
  assert.equal(calls[0].options.credentials, 'same-origin')
  assert.deepEqual(JSON.parse(calls[0].options.body), {brief:'摄像机应缓慢移动'})
})
test('an unsigned visitor receives a sign-in hint and no receipt', async t => {
  t.mock.method(globalThis,'fetch',async()=>Response.json({}, {status:401}))
  await assert.rejects(runRequirementApproval('开始开发 #4'), /站长.*登录/)
})
