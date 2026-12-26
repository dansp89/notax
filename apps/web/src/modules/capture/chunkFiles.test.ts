import { expect, test } from 'bun:test'
import { chunkFiles } from './chunkFiles'

const files = (n: number, size: number) => Array.from({ length: n }, () => ({ size }))

test('respeita quantidade e tamanho por envio', () => {
  expect(chunkFiles([])).toEqual([])
  expect(chunkFiles(files(120, 10)).map((g) => g.length)).toEqual([50, 50, 20])
  expect(chunkFiles(files(25, 2 * 1024 * 1024)).map((g) => g.length)).toEqual([10, 10, 5])
})
