const ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'

/** ULID: 48 bits de tempo e 80 bits aleatórios. */
export function ulid(now = Date.now()): string {
  let time = ''
  for (let i = 0, t = now; i < 10; i++, t = Math.floor(t / 32)) time = ALPHABET[t % 32] + time
  // 256 é múltiplo de 32: o resto não distorce o sorteio.
  return time + Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => ALPHABET[b % 32]).join('')
}
