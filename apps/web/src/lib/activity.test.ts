import { expect, test } from 'bun:test'
import { describeActivity } from './activity'

test('descreve alterações e capturas', () => {
  expect(describeActivity('document.updated', { changes: { totalAmount: { from: null, to: '10.50' }, reviewed: { from: 'false', to: 'true' } } })).toEqual({
    title: 'Alterou a nota',
    notes: ['Valor total: vazio → R$ 10,50', 'Marcou como revisada'],
  })
  expect(describeActivity('capture.completed', { replacedManualFields: ['issuerName'] }, 'xml')).toEqual({
    title: 'Completou a nota por XML',
    notes: ['Substituiu dados manuais: emitente'],
  })
  expect(describeActivity('algo.novo', {}).title).toBe('algo.novo')
})
