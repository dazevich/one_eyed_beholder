import door from './assets/audio/door.wav'
import tavern from './assets/audio/tavern.m4a'
import click from './assets/audio/click.wav'
import coins from './assets/audio/coins.wav'
import no from './assets/audio/no.wav'

const clips = { door, tavern, click, coins, no }
type Clip = keyof typeof clips
const buffers = new Map<Clip, AudioBuffer>()
let context: AudioContext | undefined
let inside = false

function play(clip: Clip) {
  const buffer = buffers.get(clip)
  if (!context || !buffer || (document.hidden && clip !== 'tavern')) return
  const source = context.createBufferSource()
  source.buffer = buffer
  if (clip === 'tavern') {
    source.loop = true
    const gain = context.createGain()
    gain.gain.setValueAtTime(0, context.currentTime)
    gain.gain.linearRampToValueAtTime(.42, context.currentTime + 1.4)
    source.connect(gain).connect(context.destination)
  } else {
    source.connect(context.destination)
  }
  source.start()
}

async function prepare(audio: AudioContext, clip: Clip) {
  try {
    const response = await fetch(clips[clip], { signal: AbortSignal.timeout(15000) })
    if (!response.ok) return
    buffers.set(clip, await audio.decodeAudioData(await response.arrayBuffer()))
    if (clip === 'tavern' && inside) play(clip)
  } catch {
    // A missing or unsupported clip should never block the game.
  }
}

export function enableSound() {
  if (context || !window.AudioContext) return
  try {
    context = new AudioContext()
  } catch {
    return
  }
  const audio = context
  const sync = () => (document.hidden ? audio.suspend() : audio.resume()).catch(() => {})
  sync()
  document.addEventListener('visibilitychange', sync)
  document.addEventListener('click', event => {
    if (event.target instanceof Element && event.target.closest('button:enabled')) play('click')
  }, true)
  const ready = prepare(audio, 'door')
  for (const clip of ['click', 'coins', 'no', 'tavern'] as const) prepare(audio, clip)
  return Promise.race([ready, new Promise<void>(resolve => setTimeout(resolve, 600))])
}

export function enterTavern() {
  inside = true
  play('door')
  play('tavern')
}

export function playResult(result: 'paid' | 'rejected') {
  play(result === 'paid' ? 'coins' : 'no')
}
