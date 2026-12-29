import { expect, test } from 'bun:test'
import { difference, groupings, hourNames, metricsPath, periodText, pointNames, previousText, readView, share, shiftMonth, shortMoney, ticks, viewQuery, weekdayNames } from './metrics'

const today = new Date(2026, 11, 28)

test('o endereço guarda a escolha, e um inválido abre o ano atual', () => {
  expect(readView({}, today)).toMatchObject({ mode: 'ano', year: '2026', month: '2026-12', from: '2026-11-29', to: '2026-12-28', issuer: '' })
  expect(readView({ ver: 'x', ano: '99', mes: '2026-13', de: ['a'], loja: '<b>' }, today)).toEqual(readView({}, today))
  const view = readView({ ver: 'datas', de: '2026-03-10', ate: '2026-03-01', loja: '11222333000181', tipo: '55' }, today)
  expect([view.from, view.to]).toEqual(['2026-03-01', '2026-03-10']) // trocadas de lugar
  expect(readView(viewQuery(view), today)).toEqual(view)
})

test('pede o intervalo inteiro', () => {
  expect(metricsPath(readView({ ver: 'mes', mes: '2024-02' }, today))).toBe('/accounting/metrics?from=2024-02-01&to=2024-02-29&by=day')
  expect(metricsPath(readView({ ver: 'anos', tipo: '65' }, today))).toBe('/accounting/metrics?by=year&model=65')
  expect([shiftMonth('2026-01', -1), shiftMonth('2026-12', 1)]).toEqual(['2025-12', '2027-01'])
})

test('agrupa só pelo que faz sentido no período', () => {
  expect(metricsPath(readView({ ver: 'mes', mes: '2026-12', por: 'week' }, today))).toBe('/accounting/metrics?from=2026-12-01&to=2026-12-31&by=week')
  expect(readView({ ver: 'mes', mes: '2026-12', por: 'year' }, today).by).toBe('')
  const view = readView({ ver: 'ano', ano: '2026', por: 'day' }, today)
  expect(readView(viewQuery(view), today)).toEqual(view)
  expect(groupings({ mode: 'datas', from: '2026-12-01', to: '2026-12-07' })).toEqual(['day'])
  expect(groupings({ mode: 'datas', from: '2026-11-20', to: '2026-12-19' })).toEqual(['day', 'week', 'month'])
  expect(groupings({ mode: 'datas', from: '2010-01-01', to: '2026-12-31' })).toEqual(['month', 'year'])
})

test('nomeia semanas, dias da semana e horas', () => {
  expect(pointNames('2026-12-28', 'week', false)).toEqual({ label: '28/12', title: 'semana de 28/12/2026 a 03/01/2027' })
  expect(pointNames('2026-12-28', 'day', false, true).label).toBe('28/12')
  expect([weekdayNames(1).title, weekdayNames(7).label]).toEqual(['Segunda', 'Dom'])
  expect([hourNames(9).title, hourNames(23).title]).toEqual(['Das 9h às 10h', 'Das 23h às 0h'])
})

test('compara sem perder centavos', () => {
  expect(difference('100.10', '100.00')).toEqual({ way: 'up', amount: '0.10', percent: '0,1%' })
  expect(difference('9999999999999.99', '9999999999999.98')).toEqual({ way: 'up', amount: '0.01', percent: 'menos de 0,1%' })
  expect(difference('50.00', '200.00')).toEqual({ way: 'down', amount: '150.00', percent: '75%' })
  expect(difference('5.00', '5.00')?.way).toBe('same')
  expect(difference('500.00', '1.00')?.percent).toBeNull()
  expect(difference('5.00', '0.00')).toBeNull()
})

test('diz com o que compara', () => {
  const month = readView({ ver: 'mes', mes: '2026-12' }, today)
  const totals = { documentCount: 0, totalAmount: '0.00' }
  expect(previousText(month, { ...totals, from: '2026-11-01', to: '2026-11-28' })).toBe('novembro de 2026 até o dia 28')
  expect(previousText(month, { ...totals, from: '2026-11-01', to: '2026-11-30' })).toBe('novembro de 2026')
  expect(previousText(readView({}, today), { ...totals, from: '2025-01-01', to: '2025-12-28' })).toBe('2025 até 28/12')
  expect(periodText(month)).toBe('em dezembro de 2026')
})

test('eixo com números redondos', () => {
  expect(ticks(0)).toEqual([0])
  expect(ticks(9300)).toEqual([0, 2500, 5000, 7500, 10000])
  expect(ticks(0.3)).toEqual([0, 0.1, 0.2, 0.3])
  for (const n of [1, 7, 99, 100, 1234.56, 8e7]) expect(ticks(n).at(-1)!).toBeGreaterThanOrEqual(n)
  expect([shortMoney(850), shortMoney(1500), shortMoney(2.3e6), shortMoney(0.5)]).toEqual(['850', '1,5 mil', '2,3 mi', '0,5'])
  expect([share('1.00', '3.00'), share('0.01', '30.00'), share('0.00', '0.00')]).toEqual(['33%', 'menos de 1%', '0%'])
  expect(pointNames('2026-12-28', 'day', false)).toEqual({ label: '28', title: 'segunda, 28/12/2026' })
  expect(pointNames('2026-12-01', 'month', true)).toEqual({ label: 'dez/26', title: 'dezembro de 2026' })
})
