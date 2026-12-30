import { expect, test } from 'bun:test'
import { deviceName } from './device'

test('nome legível do navegador e do sistema', () => {
  const end = 'AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36'
  expect(deviceName(`Mozilla/5.0 (Windows NT 10.0; Win64; x64) ${end}`)).toBe('Chrome no Windows')
  expect(deviceName(`Mozilla/5.0 (Windows NT 10.0; Win64; x64) ${end} Edg/159.0.0.0`)).toBe('Edge no Windows')
  expect(deviceName('Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1')).toBe('Safari no iPhone')
  expect(deviceName('Mozilla/5.0 (X11; Linux x86_64; rv:150.0) Gecko/20100101 Firefox/150.0')).toBe('Firefox no Linux')
  expect(deviceName('Mozilla/5.0 (Linux; Android 16; wv) Version/4.0 Chrome/140.0 Mobile Safari/537.36', true)).toBe('Aplicativo NotaX no Android')
  expect(deviceName('curl/8.0')).toBe('Dispositivo não identificado')
  expect(deviceName('')).toBe('Dispositivo não identificado')
})
