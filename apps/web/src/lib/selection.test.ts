import { expect, test } from 'bun:test'
import { useSelection } from './selection'

test('escolhe um a um, todos e todos menos um', () => {
  let ids = ['a', 'b', 'c']
  const s = useSelection(() => ids)
  s.start()
  s.toggle('b')
  expect(s.chosen.value).toEqual(['b'])
  s.toggleAll()
  expect([s.all.value, s.has('z')]).toEqual([true, true])
  s.toggle('a')
  expect([s.all.value, s.chosen.value]).toEqual([false, ['b', 'c']])
  s.toggle('c')
  expect(s.chosen.value).toEqual(['b'])
  s.stop()
  expect([s.on.value, s.chosen.value]).toEqual([false, []])
})
