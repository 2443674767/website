// An ideal device constraint falls back to the browser default when a saved
// device is unplugged or the browser has no Windows communications alias.
const preference = 'personal-hub.call-microphone'

export function openCallMicrophone(deviceId) {
  let preferred = 'communications'
  try { preferred = localStorage.getItem(preference) || preferred } catch {}
  return navigator.mediaDevices.getUserMedia({
    audio: {
      deviceId: deviceId ? { exact: deviceId } : { ideal: preferred },
      echoCancellation: true, noiseSuppression: true, autoGainControl: true,
    },
    video: false,
  })
}

export function attachCallMicrophone(container, sender, stream, onChange, notice) {
  const select = document.createElement('select')
  select.setAttribute('aria-label', '通话麦克风')
  const label = document.createElement('label')
  label.append('通话麦克风 ', select)
  const meter = document.createElement('meter')
  meter.setAttribute('aria-label', '麦克风输入电平')
  meter.title = '说话时显示麦克风输入电平'
  meter.hidden = true
  container.replaceChildren(label, meter)
  container.hidden = false

  const devices = navigator.mediaDevices
  let track = stream.getAudioTracks()[0]
  let closed = false, switching = false, revision = 0, reading = false
  function disconnected() {
    notice('麦克风已断开，请重新选择输入设备')
    void refresh()
  }
  track.addEventListener('ended', disconnected)

  async function refresh() {
    const current = ++revision
    let inputs = []
    try { inputs = (await devices.enumerateDevices()).filter(d => d.kind === 'audioinput' && d.deviceId) } catch {}
    if (closed || current !== revision) return
    const active = track.readyState === 'ended' ? '' : track.getSettings().deviceId || ''
    const options = inputs.map((d, i) => new Option(d.label || '麦克风 ' + (i + 1), d.deviceId))
    if (!inputs.some(d => d.deviceId === active)) options.unshift(new Option(track.readyState === 'ended' ? '麦克风已断开' : track.label || '当前麦克风', active))
    select.replaceChildren(...options)
    select.value = active
    select.disabled = switching || options.length < 2
  }

  select.onchange = async () => {
    if (closed || switching) return
    const id = select.value
    switching = select.disabled = true
    let next
    try {
      next = await openCallMicrophone(id)
      if (closed) return
      const replacement = next.getAudioTracks()[0]
      replacement.enabled = track.enabled
      await sender.replaceTrack(replacement)
      if (closed) return
      replacement.enabled = track.enabled
      track.removeEventListener('ended', disconnected)
      track.stop()
      track = replacement
      track.addEventListener('ended', disconnected)
      onChange(next)
      next = null
      try { localStorage.setItem(preference, id) } catch {}
    } catch {
      if (!closed) notice('切换麦克风失败，请检查设备和权限后重试')
    } finally {
      next?.getTracks().forEach(t => t.stop())
      switching = false
      if (!closed) void refresh()
    }
  }

  async function updateLevel() {
    if (reading || !container.getClientRects().length || !sender.getStats) return
    reading = true
    try {
      const stats = await sender.getStats()
      if (closed) return
      for (const stat of stats.values()) {
        if (stat.type !== 'media-source' || stat.kind !== 'audio' || typeof stat.audioLevel !== 'number') continue
        meter.value = track.enabled && track.readyState === 'live' ? stat.audioLevel : 0
        meter.hidden = false
        break
      }
    } catch { /* Some browsers do not expose sender input levels. */ }
    finally { reading = false }
  }

  void refresh()
  devices.addEventListener('devicechange', refresh)
  const timer = setInterval(updateLevel, 400)
  return () => {
    closed = true
    clearInterval(timer)
    devices.removeEventListener('devicechange', refresh)
    track.removeEventListener('ended', disconnected)
    container.hidden = true
    container.replaceChildren()
  }
}
