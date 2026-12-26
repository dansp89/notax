import { expect, test } from 'bun:test'
import { isHeif } from './loadPhoto'

const head = (size: number, ...parts: string[]) => {
  const bytes = new Uint8Array(4 + parts.join('').length)
  new DataView(bytes.buffer).setUint32(0, size)
  bytes.set(new TextEncoder().encode(parts.join('')), 4)
  return bytes
}

test('reconhece HEIC pelo conteúdo', () => {
  expect(isHeif(head(24, 'ftyp', 'heic', '\0\0\0\0', 'mif1', 'heic'))).toBe(true)
  expect(isHeif(head(24, 'ftyp', 'xxxx', '\0\0\0\0', 'miaf', 'heix'))).toBe(true)
  expect(isHeif(head(20, 'ftyp', 'isom', '\0\0\0\0', 'mp42'))).toBe(false)
  expect(isHeif(head(20, 'ftyp', 'isom', 'heic', 'mp42'))).toBe(false) // versão, não marca
  expect(isHeif(new Uint8Array([0xff, 0xd8, 0xff]))).toBe(false)
})
