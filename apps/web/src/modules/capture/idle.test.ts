import { expect, test } from 'bun:test'
import { closingIn, IDLE, WARN } from './idle'

test('avisa antes de fechar a câmera esquecida', () => {
  expect(closingIn(0, false)).toBeNull()
  expect(closingIn(IDLE - WARN - 1, false)).toBeNull()
  expect(closingIn(IDLE - 10_000, false)).toBe(10)
  expect(closingIn(IDLE + 5, false)).toBe(0)
})

test('quem corrige a chave tem mais tempo', () => {
  expect(closingIn(IDLE, true)).toBeNull()
  expect(closingIn(600_000, true)).toBe(0)
})
