import { ref } from 'vue'

/** Sons feitos na hora, sem arquivos: moedas caindo quando a nota é salva, buzina quando falha. */
const KEY = 'notax:sounds'
/** Em um lote, um som por foto viraria barulho. */
const GAP = 900
export const sounds = ref(globalThis.localStorage?.getItem(KEY) !== 'off')

let context: AudioContext | undefined
let last = 0

/** O navegador só libera o som depois de um toque: chame ao tocar na tela. */
export function wakeSounds() {
  if (!sounds.value || typeof AudioContext === 'undefined') return
  context ??= new AudioContext()
  if (context.state === 'suspended') void context.resume().catch(() => {})
}

export function toggleSounds() {
  sounds.value = !sounds.value
  localStorage.setItem(KEY, sounds.value ? 'on' : 'off')
  wakeSounds()
  last = 0
  playSaved()
}

export const playSaved = () => play(coins)
export const playFailed = () => play(horn)

function play(sound: (audio: AudioContext, at: number, out: AudioNode) => void) {
  if (!sounds.value || Date.now() - last < GAP) return
  wakeSounds()
  if (context?.state !== 'running') return
  last = Date.now()
  const out = context.createGain()
  out.gain.value = 0.35
  out.connect(context.destination)
  sound(context, context.currentTime + 0.02, out)
  setTimeout(() => out.disconnect(), 2_500)
}

/** Cada moeda soa como metal: frequências que não são múltiplas umas das outras. */
function coins(audio: AudioContext, at: number, out: AudioNode) {
  // Caem depressa e vão se acomodando, cada vez mais baixo.
  const drops = [0, 0.09, 0.16, 0.27, 0.34, 0.47, 0.53, 0.59, 0.63]
  drops.forEach((delay, i) => {
    const pitch = [2093, 2637, 2349, 3136, 2489, 2794, 2217, 2960, 2637][i]!
    const volume = 0.5 * (1 - i / (drops.length + 2)), length = i < 5 ? 0.45 : 0.22
    for (const [ratio, part] of [[1, 1], [1.51, 0.6], [2.74, 0.35]] as const) tone(audio, out, 'sine', pitch * ratio, at + delay, length / ratio, volume * part, 0.002)
  })
}

function horn(audio: AudioContext, at: number, out: AudioNode) {
  const soft = audio.createBiquadFilter()
  soft.type = 'lowpass'
  soft.frequency.value = 1500
  soft.connect(out)
  for (const [delay, length] of [[0, 0.17], [0.25, 0.32]] as const) {
    for (const pitch of [349, 440]) tone(audio, soft, 'sawtooth', pitch, at + delay, length, 0.35, 0.015, true)
  }
}

/** `hold` mantém o volume até o fim, como uma buzina; sem ele, o som morre aos poucos. */
function tone(audio: AudioContext, out: AudioNode, type: OscillatorType, pitch: number, at: number, length: number, volume: number, attack: number, hold = false) {
  const source = audio.createOscillator(), level = audio.createGain()
  source.type = type
  source.frequency.value = pitch
  level.gain.setValueAtTime(0.0001, at)
  level.gain.linearRampToValueAtTime(volume, at + attack)
  if (hold) level.gain.setValueAtTime(volume, at + length - 0.03)
  level.gain.exponentialRampToValueAtTime(0.0001, at + length)
  source.connect(level).connect(out)
  source.start(at)
  source.stop(at + length + 0.02)
}
