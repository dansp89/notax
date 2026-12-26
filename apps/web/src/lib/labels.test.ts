import { expect, test } from 'bun:test'
import { formatAccessKey, formatDate, formatDecimal, formatMoney, formatTaxId, parseMoney } from './labels'

test('formata decimais sem perder precisão', () => {
  expect(formatMoney('9999999999999.99')).toBe('R$ 9.999.999.999.999,99')
  expect(formatMoney('0.10')).toBe('R$ 0,10')
  expect(formatDecimal('0.3330')).toBe('0,333')
  expect(formatDecimal('2.0000')).toBe('2')
  expect(formatDecimal('1000')).toBe('1.000')
})

test('interpreta valores digitados', () => {
  const cases: Record<string, string | null> = {
    '10': '10', '10,5': '10.5', '10.50': '10.50', '1.234,56': '1234.56', 'R$ 1.234': '1234', '12.345.678,90': '12345678.90',
    '': null, '-1': null, '10,555': null, '1.23,4': null, abc: null,
  }
  for (const [input, want] of Object.entries(cases)) expect(parseMoney(input)).toBe(want)
})

test('formata data, chave e CNPJ, inclusive alfanumérico', () => {
  expect(formatDate('2026-12-24')).toBe('24/12/2026')
  expect(formatTaxId('12ABC34501DE35')).toBe('12.ABC.345/01DE-35')
  expect(formatTaxId('00000000191')).toBe('000.000.001-91')
  expect(formatAccessKey('123456789')).toBe('1234 5678 9')
})
