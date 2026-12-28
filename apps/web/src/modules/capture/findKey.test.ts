import { expect, test } from 'bun:test'
import { findKey, groupKey } from './findKey'

/** Emitente e nota fictícios. */
const digit = (s: string) => {
  const sum = [...s].reverse().reduce((t, c, i) => t + (c.charCodeAt(0) - 48) * (2 + (i % 8)), 0) % 11
  return sum > 1 ? String(11 - sum) : '0'
}
const make = (root: string, model = '65', month = '01') => {
  const first = root + digit(root)
  const key = `1326${month}${first}${digit(first)}${model}0010000012341123456780`.slice(0, 43)
  return key + digit(key)
}
const key = make('112223330001')

test('acha a chave no meio do cupom, em grupos e em duas linhas', () => {
  expect(key).toHaveLength(44)
  const printed = groupKey(key)
  expect(findKey(`Consulte pela Chave de Acesso em\nwww.exemplo.com/nfce\n${printed}\nCONSUMIDOR 123`)).toBe(key)
  expect(findKey(`TOTAL R$ 10,00\n${printed.slice(0, 29)}\n${printed.slice(29)}\n`)).toBe(key)
})

test('desfaz as trocas comuns entre letras e números', () => {
  expect(findKey(key.replaceAll('0', 'O').replaceAll('1', 'l'))).toBe(key)
})

test('aceita CNPJ com letras', () => {
  const letters = make('12ABC34501DE')
  expect(findKey(groupKey(letters))).toBe(letters)
})

test('não devolve uma chave com erro de leitura', () => {
  for (let i = 0; i < 44; i++) {
    const wrong = key.slice(0, i) + ((Number(key[i]) + 1) % 10) + key.slice(i + 1)
    expect(findKey(wrong)).toBeNull()
  }
  expect(findKey(key.slice(1))).toBeNull()
  expect(findKey(make('112223330001', '55'))).toBeNull()
  expect(findKey(make('112223330001', '65', '13'))).toBeNull()
})
