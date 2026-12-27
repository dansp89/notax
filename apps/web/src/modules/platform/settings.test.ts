import { expect, test } from 'bun:test'
import { groups, labels } from './settings'

test('toda configuração aparece em uma aba, e só em uma', () => {
  expect(Object.values(groups).flat().sort()).toEqual(Object.keys(labels).sort() as never)
})
