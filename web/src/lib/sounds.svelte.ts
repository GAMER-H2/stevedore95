// System sounds. They are kept in memory, so that one can still play after
// logging off, and without waiting for the server.
import { t } from './i18n'
import { getToken, q } from './api'
import { server } from './state.svelte'

export const events = [
  ['startup', t`Log on`], ['exit', t`Log off or shut down`], ['error', t`Error message`], ['warning', t`Warning message`], ['question', t`Question`],
  ['info', t`Information message`], ['beep', t`Click outside a message`], ['done', t`Long task finished`], ['message', t`New message`], ['won', t`Minesweeper won`],
] as const
export type SoundEvent = (typeof events)[number][0]

let audio: AudioContext | undefined
const loaded = new Map<string, Promise<AudioBuffer | null>>()
/** So that a click right after another sound doesn't make a mess. */
let playing: AudioBufferSourceNode | undefined

function load(name: string): Promise<AudioBuffer | null> {
  let p = loaded.get(name)
  if (!p) {
    p = (async () => {
      try {
        audio ??= new AudioContext()
        const r = await fetch('/api/sounds/' + q(name), { headers: { Authorization: 'Bearer ' + getToken() } })
        if (!r.ok) throw new Error()
        return await audio.decodeAudioData(await r.arrayBuffer())
      } catch {
        loaded.delete(name) // it may work the next time
        return null
      }
    })()
    loaded.set(name, p)
  }
  return p
}
/** After a file was replaced or deleted. */
export const forget = () => loaded.clear()

/** Browsers keep a page silent until the first click or key press. Start then, so the first sound isn't late. */
const wake = () => void audio?.resume()
addEventListener('pointerdown', wake, true)
addEventListener('keydown', wake, true)

export function preload(sounds: Record<string, string> | null) {
  for (const n of new Set(Object.values(sounds ?? {}))) if (n) load(n)
}

/** Plays a file from the sounds folder. Resolves to false if it can't be played. */
export async function playFile(name: string, volume: number): Promise<boolean> {
  const buffer = await load(name)
  if (!buffer || !audio) return false
  const asked = Date.now()
  // Firefox can take over a second to open the sound card. Any later, and the sound has lost its meaning.
  await Promise.race([audio.resume(), new Promise((r) => setTimeout(r, 2000))])
  if (audio.state !== 'running' || Date.now() - asked > 2500) return true
  playing?.stop()
  const source = new AudioBufferSourceNode(audio, { buffer })
  source.connect(new GainNode(audio, { gain: (volume / 100) ** 2 })).connect(audio.destination)
  source.start()
  source.onended = () => playing === source && (playing = undefined)
  playing = source
  return true
}

export function play(event: SoundEvent) {
  const s = server.settings
  const name = s?.sounds?.[event]
  if (s && name && !s.mute) playFile(name, s.volume)
}
