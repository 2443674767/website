// NDJSON records and multibyte characters may both span network reads.
export async function readAiTurn(response, receive, started) {
  if (!response.headers.get('content-type')?.startsWith('application/x-ndjson') || !response.body) {
    throw new Error('AI 回答格式异常，请重试。')
  }
  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8', { fatal: true })
  let buffer = '', turnId = 0, complete = false
  function record(line) {
    if (!line.trim()) return
    const event = JSON.parse(line)
    if (event.type === 'error') throw new Error(event.error || 'AI 回答中断，请重试。')
    if (event.type === 'start' && !turnId && event.turn_id > 0) {
      turnId = event.turn_id
      started?.(event.can_submit === true)
    } else if (event.type === 'delta' && turnId && !complete && typeof event.text === 'string') receive(event.text)
    else if (event.type === 'done' && turnId && !complete && event.turn_id === turnId) complete = true
    else throw new Error('AI 回答格式异常，请重试。')
  }
  try {
    while (true) {
      const { value, done } = await reader.read()
      buffer += decoder.decode(value, { stream: !done })
      const lines = buffer.split('\n')
      buffer = lines.pop()
      for (const line of lines) record(line)
      if (done) break
    }
    record(buffer)
    if (!complete) throw new Error('回答连接中断，请重试。')
    return turnId
  } finally {
    if (!complete) await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
