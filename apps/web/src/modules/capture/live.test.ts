import { expect, test } from 'bun:test'
import { createLive, summarize, type Scene } from './live'

const scene = (light: number, detail = 10): Scene => ({ thumb: Array(144).fill(light), detail })

test('papel impresso tem contraste, e mesa lisa não', () => {
  const [w, h] = [48, 48]
  expect(summarize(new Uint8Array(w * h).fill(120), w, h).detail).toBe(0)
  const print = Uint8Array.from({ length: w * h }, (_, i) => (i % 4 < 2 ? 230 : 40))
  expect(summarize(print, w, h).detail).toBeGreaterThan(3)
})

test('só envia com a câmera parada em algo impresso', () => {
  const live = createLive(() => 0)
  expect(live.offer(scene(100))).toBe(false) // ainda não se sabe se está parada
  expect(live.offer(scene(150))).toBe(false)
  expect(live.offer(scene(150, 1))).toBe(false)
  expect(live.offer(scene(150))).toBe(true)
})

test('não insiste na mesma imagem nem na de um cupom já lido', () => {
  let at = 0
  const live = createLive(() => at)
  const tries = (light: number) => {
    let sent = 0
    for (let i = 0; i < 6; i++) {
      if (live.offer(scene(light))) {
        sent++
        live.failed()
      }
      at += 3_000
    }
    return sent
  }
  expect(tries(100)).toBe(2)
  expect(tries(150)).toBe(2)
  live.offer(scene(200))
  live.read()
  at += 3_000
  expect(tries(200)).toBe(0)
  expect(tries(100)).toBe(2)
})

test('para depois de muitas falhas seguidas e volta depois de uma leitura', () => {
  let at = 0, sent = 0
  const live = createLive(() => at)
  for (let i = 0; i < 60; i++, at += 3_000) {
    if (live.offer(scene(i % 6 < 3 ? 100 : 150))) {
      sent++
      live.failed()
    }
  }
  expect(sent).toBe(8)
  expect(live.tired).toBe(true)
  live.read()
  expect(live.tired).toBe(false)
})
