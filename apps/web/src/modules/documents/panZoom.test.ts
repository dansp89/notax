import { expect, test } from 'bun:test'
import { place } from './panZoom'

test('a folha ampliada não sai da área', () => {
  expect(place(40, 300, 900)).toBe(0)
  expect(place(-250, 300, 900)).toBe(-250)
  expect(place(-800, 300, 900)).toBe(-600)
})

test('a folha menor que a área fica no centro', () => {
  expect(place(-50, 300, 200)).toBe(50)
  expect(place(0, 300, 300)).toBe(0)
})
