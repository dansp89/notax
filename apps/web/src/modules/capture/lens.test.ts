import { expect, test } from 'bun:test'
import { backLenses, mainLens } from './lens'

const camera = (deviceId: string, label: string, kind = 'videoinput') => ({ deviceId, label, kind })

test('usa a lente principal do Android, e não a primeira da lista', () => {
  const lenses = backLenses([camera('a', 'camera2 1, facing front'), camera('b', 'camera2 2, facing back'), camera('c', 'camera2 0, facing back'), camera('d', 'Back microphone', 'audioinput')])
  expect(lenses.map((l) => l.deviceId)).toEqual(['b', 'c'])
  expect(mainLens(lenses)?.deviceId).toBe('c')
})

test('nos outros aparelhos, fica a lente que o sistema escolheu', () => {
  expect(mainLens(backLenses([camera('a', 'Back Triple Camera'), camera('b', 'Back Camera')]))).toBeUndefined()
})
