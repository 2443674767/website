// The blog administrator's HttpOnly cookie is scoped to /api/blog/admin.
export async function runRequirementApproval(text, signal) {
  const match = /^(?:确认开发|开始开发)\s*[#＃]\s*([1-9]\d*)(?:\s+([\s\S]+))?$/u.exec(text.trim())
  if (!match) return null
  const [, id, brief] = match
  const response = await fetch('/api/blog/admin/ai/requirements/' + id + '/approve', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(brief ? { brief: brief.trim() } : {}),
    signal,
  })
  if (response.status === 401) throw new Error('请先在本站 /admin/ 使用站长账号登录，再回到开发版确认。')
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || '确认失败，请重试。')
  return '需求 #' + id + ' 已确认，开发交接编号 #' + data.id + '。发送「查询进度 #' + id + '」可查看最新状态。'
}
