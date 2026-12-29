export type Sighting = 'new' | 'again' | 'same'

/**
 * Tempo fora da imagem para um cupom contar como mostrado de novo. Num aparelho lento,
 * uma leitura leva segundos e pode falhar: também é preciso haver várias sem ele.
 */
const AWAY = 5_000
const MISSES = 3

/**
 * Lembra os cupons lidos enquanto a câmera fica aberta. O mesmo cupom continua na
 * imagem por muitos quadros, e só o primeiro deles vale. O QR Code e a chave da
 * mesma nota são um cupom só.
 */
export function createSequence(now = Date.now) {
  const seen = new Map<string, { at: number; turn: number; failed: boolean }>()
  let turn = 0
  const idOf = (value: string) => value.match(/\d{6}[A-Z0-9]{12}\d{26}/)?.[0] ?? value
  return {
    /** 'new': enviar; 'again': já lido, e a pessoa o mostrou de novo; 'same': ainda é o mesmo quadro. */
    see(value: string): Sighting {
      const id = idOf(value), before = seen.get(id), at = now()
      turn++
      if (!before) {
        seen.set(id, { at, turn, failed: false })
        return 'new'
      }
      const returned = at - before.at > AWAY && turn - before.turn > MISSES
      before.at = at
      before.turn = turn
      if (!returned) return 'same'
      if (!before.failed) return 'again'
      before.failed = false
      return 'new'
    },
    /** Uma leitura que não achou cupom algum. */
    miss() {
      turn++
    },
    /** O envio falhou: mostrar o cupom de novo tenta outra vez. */
    fail(value: string) {
      const entry = seen.get(idOf(value))
      if (entry) entry.failed = true
    },
  }
}
