import { expect, test } from 'bun:test'
import { resist, TRIGGER } from './pull'

test('puxar fica mais pesado e nunca passa do limite', () => {
  expect(resist(-20)).toBe(0)
  expect(resist(60)).toBeLessThan(TRIGGER)
  expect(resist(180)).toBeGreaterThan(TRIGGER)
  expect(resist(5000)).toBeLessThanOrEqual(96)
})
