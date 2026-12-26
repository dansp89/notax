import { expect, test } from 'bun:test'
import { captureLinkToken, linkToken } from './linkToken'

test('captura somente fragmentos com token', () => {
  expect(captureLinkToken('')).toBe(false)
  expect(captureLinkToken('#secao')).toBe(false)
  expect(captureLinkToken('#token=abc-_1')).toBe(true)
  expect(linkToken.value).toBe('abc-_1')
})
