import { expect, test } from 'bun:test'
import { keyRegion, onScreen, placeOf, type Word } from './frame'

const word = (text: string, x: number, y: number): Word => ({ text, bbox: { x0: x, y0: y, x1: x + 60, y1: y + 20 } })

test('o quadro acompanha a inclinação do QR Code sem dar voltas', () => {
  expect(placeOf([{ x: 0, y: 0 }, { x: 10, y: 0 }, { x: 10, y: 10 }, { x: 0, y: 10 }])).toEqual({ x: 5, y: 5, width: 10, height: 10, turn: 0 })
  const upsideDown = placeOf([{ x: 10, y: 10 }, { x: 0, y: 10 }, { x: 0, y: 0 }, { x: 10, y: 0 }])
  expect(Math.abs(upsideDown!.turn)).toBe(0)
  expect(placeOf([])).toBeUndefined()
})

test('o lugar no vídeo vira o lugar na tela, com as sobras cortadas', () => {
  const video = { videoWidth: 1920, videoHeight: 1080, clientWidth: 360, clientHeight: 360 }
  const p = onScreen({ x: 960, y: 540, width: 300, height: 300, turn: 5 }, video)
  expect([p.x, p.y, p.width, p.turn]).toEqual([180, 180, 100, 5])
})

test('a chave é localizada mesmo com um grupo ilegível, longe dos outros números', () => {
  const key = ['1326', '1111', '2223', '33OO', '0181', '6500'].map((t, i) => word(t, i * 70, 200)).concat(['1000', '0001', '2311', '2345'].map((t, i) => word(t, i * 70, 230)))
  expect(keyRegion([word('11222333000181', 0, 20), word('TOTAL', 0, 60), ...key, word('000000123', 0, 260)])).toEqual({ x0: 0, y0: 200, x1: 410, y1: 250 })
  expect(keyRegion([word('1234', 0, 0), word('TOTAL', 80, 0)])).toBeUndefined()
})
