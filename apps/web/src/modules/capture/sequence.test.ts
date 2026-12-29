import { expect, test } from 'bun:test'
import { createSequence } from './sequence'

const key = '13261211222333000181650010000012341123456780'

test('cada cupom vale uma vez, pelo QR Code ou pela chave', () => {
  let time = 0
  const away = () => {
    for (let i = 0; i < 20; i++) s.miss()
    time += 6000
  }
  const s = createSequence(() => time)
  expect(s.see(`https://exemplo.com/nfce?p=${key}|2|1|1|ABC`)).toBe('new')
  time += 200
  expect(s.see(`https://exemplo.com/nfce?p=${key}|2|1|1|ABC`)).toBe('same')
  expect(s.see(key)).toBe('same')
  expect(s.see('outro código')).toBe('new')
  away()
  expect(s.see(key)).toBe('again')
})

test('parado na câmera, um cupom recusado não é reenviado; mostrado de novo, sim', () => {
  let time = 0
  const away = () => {
    for (let i = 0; i < 20; i++) s.miss()
    time += 6000
  }
  const s = createSequence(() => time)
  s.see(key)
  s.fail(key)
  for (let i = 0; i < 50; i++) {
    time += 300
    expect(s.see(key)).toBe('same')
  }
  away()
  expect(s.see(key)).toBe('new')
  away()
  expect(s.see(key)).toBe('again')
})

test('leitura lenta: o cupom que não saiu da imagem não conta como mostrado de novo', () => {
  let time = 0
  const s = createSequence(() => time)
  s.see(key)
  s.miss()
  time += 8000
  expect(s.see(key)).toBe('same')
})
