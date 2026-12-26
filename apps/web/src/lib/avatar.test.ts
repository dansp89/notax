import { expect, test } from 'bun:test'
import { initials } from './avatar'

test('iniciais do nome', () => {
  expect(initials('Develop Master')).toBe('DM')
  expect(initials('  ana  maria de souza ')).toBe('AS')
  expect(initials('Érica')).toBe('É')
  expect(initials('')).toBe('')
})
