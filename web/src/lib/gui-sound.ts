// The sound of graphical programs on the server (internal/viewer/sound.go).
import { Timeline, RATE } from './gui-timeline'
import { server } from './state.svelte'

let audio: AudioContext | undefined
let gain: GainNode | undefined
let ws: WebSocket | undefined
let lines: Timeline[] = []

/** Opens the sound card, which takes some browsers a moment. */
export function ready() {
  if (!audio) {
    audio = new AudioContext({ sampleRate: RATE, latencyHint: 'interactive' })
    gain = new GainNode(audio)
    gain.connect(audio.destination)
  }
  wake()
}
/** Browsers keep a page silent until the first click or key press. */
function wake() {
  if (audio?.state === 'suspended') audio.resume().catch(() => {})
}
addEventListener('pointerdown', wake, true)
addEventListener('keydown', wake, true)

export function hush() {
  ws?.close()
  ws = undefined
}

export function listen(path: string) {
  hush()
  const sock = (ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}${path}`))
  sock.binaryType = 'arraybuffer'
  lines = [new Timeline(), new Timeline()]
  let got = 0
  sock.onmessage = (e: MessageEvent<ArrayBuffer>) => {
    got += e.data.byteLength
    if (got > 9000) {
      sock.send(String(got))
      got = 0
    }
    const line = lines[new Uint8Array(e.data)[0]!]!
    if (e.data.byteLength === 1) line.pause()
    else piece(line, new Int16Array(e.data.slice(1)))
  }
}

function piece(line: Timeline, samples: Int16Array) {
  ready()
  const a = audio!, s = server.settings, n = samples.length / 2
  gain!.gain.value = ((s?.volume ?? 100) / 100) ** 2 // muting is for the sounds of the desktop itself
  const at = line.add(n, a.currentTime * RATE)
  if (!at) return
  const buffer = new AudioBuffer({ length: n + at.stretch, numberOfChannels: 2, sampleRate: RATE })
  for (const c of [0, 1]) {
    const out = buffer.getChannelData(c)
    const step = (n - 1) / (out.length - 1)
    for (let i = 0; i < out.length; i++) {
      const x = Math.min(i * step, n - 1), j = Math.floor(x), k = Math.min(j + 1, n - 1)
      out[i] = (samples[2 * j + c]! + (samples[2 * k + c]! - samples[2 * j + c]!) * (x - j)) / 32768
    }
  }
  const source = new AudioBufferSourceNode(a, { buffer })
  source.connect(gain!)
  source.start(at.at / RATE)
}
