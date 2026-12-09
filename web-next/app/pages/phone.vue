<script setup lang="ts">
import { api, useAuthStore } from '~/stores/auth'

type Phase = 'offline' | 'connecting' | 'ready' | 'dialing' | 'alerting' | 'ringing' | 'active' | 'ending'

const auth = useAuthStore()
const devices = ref<{ id: string; name?: string }[]>([])
const device = ref('')
const phase = ref<Phase>('offline')
const peer = ref('')
const number = ref(localStorage.getItem('phone.lastNumber') || '')
const problem = ref('')
const codec = ref('')
const busy = ref(false)
const activeSince = ref(0)
const now = ref(Date.now())

const labels: Record<Phase, string> = {
  offline: '未连接', connecting: '连接中…', ready: '就绪', dialing: '正在呼叫…',
  alerting: '对方振铃中…', ringing: '来电', active: '通话中', ending: '正在挂断…',
}
const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '*', '0', '#']
// Local, service (e.g. 888) or international numbers; the IMS core adds the
// home network's phone-context to numbers without "+".
const dialable = /^([0-9]{1,15}|\+[1-9][0-9]{6,14})$/

const inCall = computed(() => ['dialing', 'alerting', 'ringing', 'active', 'ending'].includes(phase.value))
const duration = computed(() => {
  if (phase.value !== 'active' || !activeSince.value) return ''
  const s = Math.max(0, Math.floor((now.value - activeSince.value) / 1000))
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
})

let ws: WebSocket | null = null
let ac: AudioContext | null = null
let node: AudioWorkletNode | null = null
let stream: MediaStream | null = null
let source: MediaStreamAudioSourceNode | null = null
let id = ''
let epoch = 0
let ringTimer: ReturnType<typeof setInterval> | undefined
let clock: ReturnType<typeof setInterval> | undefined
let onReady: ((ok: boolean) => void) | null = null

function normalize(raw: string) {
  const n = raw.replace(/[\s\-().]/g, '')
  return n.startsWith('00') ? '+' + n.slice(2) : n
}

function stopRing() { if (ringTimer) clearInterval(ringTimer); ringTimer = undefined }
function ring() {
  stopRing()
  const tone = () => {
    if (!ac || ac.state !== 'running') return
    const o = ac.createOscillator(), g = ac.createGain()
    o.frequency.value = 440
    g.gain.setValueAtTime(0.045, ac.currentTime)
    g.gain.exponentialRampToValueAtTime(0.001, ac.currentTime + 0.35)
    o.connect(g); g.connect(ac.destination); o.start(); o.stop(ac.currentTime + 0.4)
  }
  tone(); ringTimer = setInterval(tone, 2500)
}
function releaseMic() {
  source?.disconnect(); source = null
  stream?.getTracks().forEach(t => t.stop()); stream = null
  node?.port.postMessage('')
}
function clearCall() {
  stopRing(); releaseMic()
  if (clock) clearInterval(clock); clock = undefined
  id = ''; peer.value = ''; codec.value = ''; busy.value = false; activeSince.value = 0
}
function disconnect() {
  epoch++
  const s = ws; ws = null
  if (s) { s.onclose = null; s.close() }
  clearCall()
  node?.disconnect(); node = null
  if (ac) { void ac.close(); ac = null }
  phase.value = 'offline'
  onReady?.(false); onReady = null
}

function onEvent(s: WebSocket, data: unknown) {
  if (ws !== s) return
  if (data instanceof ArrayBuffer) {
    // Network audio: early media (ringback) while calling, then the call.
    if (['dialing', 'alerting', 'active'].includes(phase.value)) node?.port.postMessage(data, [data])
    return
  }
  const e = JSON.parse(data as string)
  switch (e.type) {
    case 'ready':
      phase.value = 'ready'; onReady?.(true); onReady = null; break
    case 'dialing':
      id = e.call_id; peer.value = e.peer || peer.value; phase.value = 'dialing'; busy.value = false; break
    case 'alerting':
      if (e.codec) { codec.value = e.codec; node?.port.postMessage(e.codec) }
      if (phase.value === 'dialing') phase.value = 'alerting'
      break
    case 'ringing':
      id = e.call_id; peer.value = e.peer; phase.value = 'ringing'; busy.value = false; ring(); break
    case 'active':
      id = e.call_id; codec.value = e.codec; phase.value = 'active'; busy.value = false
      stopRing(); node?.port.postMessage(e.codec)
      activeSince.value = Date.now(); now.value = activeSince.value
      clock = setInterval(() => { now.value = Date.now() }, 1000)
      break
    case 'ended':
      clearCall(); phase.value = 'ready'; break
    case 'error':
      problem.value = e.message; busy.value = false
      if (phase.value !== 'active') releaseMic()
      break
  }
}

// Resolves true once the browser owns the handset ("ready").
async function connect(): Promise<boolean> {
  if (phase.value === 'ready') return true
  if (phase.value !== 'offline') return false
  if (!device.value) { problem.value = '没有可用设备'; return false }
  problem.value = ''; phase.value = 'connecting'
  const version = ++epoch
  try {
    if (!window.isSecureContext) throw Error('请通过 localhost SSH 隧道或 HTTPS 打开电话页面')
    ac = new AudioContext()
    await ac.resume()
    await ac.audioWorklet.addModule('/phone-audio.js')
    if (version !== epoch) return false
    node = new AudioWorkletNode(ac, 'nyan-phone', { numberOfInputs: 1, numberOfOutputs: 1, outputChannelCount: [1] })
    node.connect(ac.destination)
    const s = new WebSocket(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/api/webphone/session`)
    ws = s
    s.binaryType = 'arraybuffer'
    node.port.onmessage = ({ data }) => {
      if (phase.value === 'active' && s.readyState === WebSocket.OPEN && s.bufferedAmount < 3200) s.send(data)
    }
    const ready = new Promise<boolean>(r => { onReady = r })
    s.onopen = () => s.send(JSON.stringify({ type: 'login', token: auth.token, device_id: device.value }))
    s.onmessage = ({ data }) => onEvent(s, data)
    s.onerror = () => { problem.value = '电话连接失败' }
    s.onclose = ev => {
      if (ws !== s) return
      disconnect()
      if (!problem.value) problem.value = ev.code === 1013 ? '设备未就绪、未注册或已有其他页面占用' : '电话连接已断开，请重试'
    }
    return await ready
  } catch (e) {
    if (version === epoch) { disconnect(); problem.value = String(e) }
    return false
  }
}

async function useMic() {
  const mic = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true }, video: false })
  if (!ac || !node) { mic.getTracks().forEach(t => t.stop()); return false }
  stream = mic; source = ac.createMediaStreamSource(mic); source.connect(node)
  return true
}

function send(type: string, extra: Record<string, unknown> = {}) {
  ws?.send(JSON.stringify({ type, call_id: id, ...extra }))
}

async function dial() {
  if (busy.value || inCall.value) return
  const target = normalize(number.value)
  if (!dialable.test(target)) { problem.value = '请输入本地号码、客服短号，或 + 开头的国际号码'; return }
  problem.value = ''; busy.value = true
  let sent = false
  try {
    if (!await connect()) return
    if (!await useMic()) return
    number.value = target
    localStorage.setItem('phone.lastNumber', target)
    peer.value = target
    send('dial', { number: target })
    sent = true
  } catch (e) {
    problem.value = String(e); releaseMic()
  } finally {
    if (!sent) busy.value = false
  }
}

async function answer() {
  if (busy.value || phase.value !== 'ringing') return
  busy.value = true; problem.value = ''
  try {
    const call = id
    if (!await useMic() || id !== call || phase.value !== 'ringing') return
    stopRing(); send('answer')
  } catch (e) { problem.value = String(e); busy.value = false }
}

function hangup() {
  if (!ws || !id) return
  send(phase.value === 'ringing' ? 'reject' : 'hangup')
  releaseMic(); stopRing(); phase.value = 'ending'
}

function press(k: string) {
  if (inCall.value) return
  problem.value = ''
  number.value += k
}
function backspace() { if (!inCall.value) number.value = number.value.slice(0, -1) }

onMounted(async () => {
  try {
    const { data } = await api.get('/devices')
    devices.value = data.devices || []
    device.value = devices.value[0]?.id || ''
  } catch { problem.value = '无法读取设备' }
})
onBeforeUnmount(disconnect)
</script>

<template>
  <div class="space-y-5">
    <PageHeader title="电话" description="在此网页拨打或接听普通电话。关闭页面会挂断；仅在通话时使用麦克风。" />
    <div class="tile p-5 max-w-sm space-y-4">
      <label class="flex items-center justify-between gap-3 text-sm">
        <span class="text-muted">设备</span>
        <select v-model="device" :disabled="phase !== 'offline'" class="border border-default rounded px-2 py-1 bg-default min-w-0">
          <option v-for="d in devices" :key="d.id" :value="d.id">{{ d.name || d.id }}</option>
        </select>
      </label>

      <div class="text-center py-2" aria-live="polite">
        <p class="text-sm text-muted">{{ labels[phase] }}<span v-if="duration"> · {{ duration }}</span></p>
        <p class="text-2xl font-semibold tracking-wide min-h-9 break-all">{{ inCall ? peer : number || '\u00a0' }}</p>
        <p v-if="codec && phase === 'active'" class="text-xs text-dimmed">{{ codec }}</p>
      </div>

      <template v-if="!inCall">
        <UInput v-model="number" type="tel" inputmode="tel" placeholder="手机号、客服短号（如 888）或 +国家码" aria-label="拨号号码" class="w-full" size="lg" @keydown.enter="dial" />
        <div class="grid grid-cols-3 gap-2">
          <UButton v-for="k in keys" :key="k" color="neutral" variant="soft" size="xl" block class="text-lg font-medium" @click="press(k)">{{ k }}</UButton>
        </div>
        <div class="grid grid-cols-3 gap-2 items-center">
          <span />
          <UButton icon="i-lucide-phone" color="success" size="xl" block :loading="busy || phase === 'connecting'" :disabled="!number || !device" aria-label="拨打" @click="dial" />
          <UButton icon="i-lucide-delete" color="neutral" variant="ghost" size="xl" block :disabled="!number" aria-label="退格" @click="backspace" />
        </div>
      </template>

      <div v-else class="flex justify-center gap-6 py-2">
        <UButton v-if="phase === 'ringing'" icon="i-lucide-phone" color="success" size="xl" :loading="busy" aria-label="接听" @click="answer">接听</UButton>
        <UButton icon="i-lucide-phone-off" color="error" size="xl" :disabled="phase === 'ending'" :aria-label="phase === 'ringing' ? '拒接' : '挂断'" @click="hangup">{{ phase === 'ringing' ? '拒接' : '挂断' }}</UButton>
      </div>

      <div class="flex items-center justify-between text-xs text-muted">
        <span>{{ phase === 'offline' ? '拨号时自动连接；也可先连接以接听来电' : '已连接，可接听来电' }}</span>
        <UButton v-if="phase === 'offline'" size="xs" variant="link" :disabled="!device" @click="connect">连接</UButton>
        <UButton v-else-if="phase === 'ready'" size="xs" variant="link" color="neutral" @click="disconnect">断开</UButton>
      </div>
      <p v-if="problem" role="alert" class="text-sm text-error">{{ problem }}</p>
    </div>
  </div>
</template>
