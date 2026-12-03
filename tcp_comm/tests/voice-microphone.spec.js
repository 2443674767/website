import { test, expect } from '@playwright/test'

async function join(browser, name, desktop, communications = false) {
  const page = await browser.newPage({ permissions: ['microphone'] })
  await page.goto('/')
  await page.getByLabel('你的昵称').fill(name)
  await page.getByRole('button', { name: '进入聊天室', exact: true }).click()
  await expect(page.locator('#connection-label')).toHaveText('已连接')
  // Only the physical devices are simulated. Both browsers use the real SFU,
  // codec and decoder. The desktop has a silent default input and a USB mic.
  await page.evaluate(({ desktop, communications }) => {
    const NativePeer = window.RTCPeerConnection
    window.RTCPeerConnection = class extends NativePeer {
      constructor(...args) { super(...args); window.testPeer = this }
    }
    const devices = navigator.mediaDevices
    const available = communications ? ['default', 'communications', 'usb'] : ['default', 'usb']
    devices.enumerateDevices = async () => available.map(deviceId => ({
      kind: 'audioinput', deviceId, label: deviceId === 'usb' ? 'USB 麦克风' : '默认输入'
    }))
    devices.getUserMedia = async ({ audio }) => {
      const ideal = audio.deviceId?.ideal
      const selected = audio.deviceId?.exact || (available.includes(ideal) ? ideal : 'default')
      const ctx = new AudioContext()
      await ctx.resume()
      const dest = ctx.createMediaStreamDestination()
      const oscillator = ctx.createOscillator()
      const gain = ctx.createGain()
      gain.gain.value = desktop && selected === 'default' ? 0 : 0.2
      oscillator.connect(gain).connect(dest)
      oscillator.start()
      const track = dest.stream.getAudioTracks()[0]
      track.getSettings = () => ({ deviceId: selected })
      return dest.stream
    }
  }, { desktop, communications })
  await page.getByRole('button', { name: '加入群语音', exact: true }).click()
  await expect(page.locator('#voice-status')).toHaveText('通话中')
  return page
}

const receivedEnergy = page => page.evaluate(async () => {
  const reports = [...(await window.testPeer.getStats()).values()]
  return reports.filter(r => r.type === 'inbound-rtp' && r.kind === 'audio')
    .reduce((sum, r) => sum + r.totalAudioEnergy, 0)
})

test('switching a silent desktop input restores outgoing audio during the same call', async ({ browser }) => {
  const desktop = await join(browser, '电脑麦克风', true)
  const phone = await join(browser, '接听端', false)
  try {
    await expect.poll(() => receivedEnergy(desktop)).toBeGreaterThan(0.005)
    expect(await receivedEnergy(phone)).toBeLessThan(0.001)
    await desktop.getByRole('button', { name: '静音麦克风' }).click()
    await desktop.getByLabel('通话麦克风').selectOption('usb')
    await expect.poll(() => desktop.evaluate(() => {
      const track = window.testPeer.getSenders().find(s => s.track?.kind === 'audio').track
      return [track.getSettings().deviceId, track.enabled]
    })).toEqual(['usb', false])
    await desktop.getByRole('button', { name: '开启麦克风' }).click()
    await expect.poll(() => receivedEnergy(phone)).toBeGreaterThan(0.005)
    await expect(desktop.locator('#voice-status')).toHaveText('通话中')
  } finally {
    await Promise.all([desktop.close(), phone.close()])
  }
})

test('uses the communications microphone when the desktop default input is silent', async ({ browser }) => {
  const desktop = await join(browser, '通信麦克风', true, true)
  const phone = await join(browser, '手机接听端', false)
  try {
    await expect(desktop.getByLabel('通话麦克风')).toHaveValue('communications')
    await expect.poll(() => receivedEnergy(phone)).toBeGreaterThan(0.005)
    await expect.poll(() => receivedEnergy(desktop)).toBeGreaterThan(0.005)
  } finally {
    await Promise.all([desktop.close(), phone.close()])
  }
})
