import { expect, test } from 'bun:test'
import { findTurn, flatten } from './straighten'

/** Linhas de "texto" tracejadas, giradas, sobre um papel com sombra. */
function page(turn: number, size = 400) {
  const gray = new Uint8Array(size * size)
  const sin = Math.sin((turn * Math.PI) / 180), cos = Math.cos((turn * Math.PI) / 180)
  for (let y = 0; y < size; y++)
    for (let x = 0; x < size; x++) {
      const dx = x - size / 2, dy = y - size / 2
      const u = dx * cos - dy * sin + 1000, v = dx * sin + dy * cos + 1000
      const ink = v % 24 < 9 && (u + Math.floor(v / 24) * 7) % 11 < 6 && Math.hypot(dx, dy) < 180
      gray[y * size + x] = (ink ? 0.35 : 1) * (90 + (150 * x) / size)
    }
  return gray
}

test('acha a inclinação, mesmo com sombra e com a foto deitada', () => {
  for (const turn of [0, 5, -12, 30, 90, 84]) {
    const found = findTurn(flatten(page(turn), 400, 400), 400, 400)
    expect(Math.abs(found - turn)).toBeLessThanOrEqual(0.5)
  }
})

test('o papel fica branco e a tinta, escura, dos dois lados da sombra', () => {
  const gray = new Uint8Array(400 * 400).map((_, i) => 60 + (180 * (i % 400)) / 400)
  for (const x of [50, 350]) gray[200 * 400 + x] = gray[200 * 400 + x]! * 0.4
  const flat = flatten(gray, 400, 400)
  for (const x of [50, 350]) {
    expect(flat[200 * 400 + x]).toBeLessThan(60)
    expect(flat[100 * 400 + x]).toBe(255)
  }
})
