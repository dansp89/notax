/** Letras que a leitura de texto costuma trocar por números. */
const lookalikes: Record<string, string> = { O: '0', Q: '0', D: '0', I: '1', L: '1', Z: '2', A: '4', S: '5', G: '6', T: '7', B: '8' }
const toDigits = (text: string) => text.replace(/[A-Z]/g, (c) => lookalikes[c] ?? c)

/**
 * Procura no texto lido de uma foto uma chave de acesso de NFC-e. Só devolve a que
 * passa em todas as conferências: um caractere lido errado não vira outra nota.
 */
export function findKey(text: string): string | null {
  // A impressão separa a chave em grupos e, às vezes, em duas linhas.
  const all = text.toUpperCase().replace(/[^A-Z0-9]/g, '')
  for (let i = 0; i + 44 <= all.length; i++) {
    const issuer = all.slice(i + 6, i + 18)
    const head = toDigits(all.slice(i, i + 6)), tail = toDigits(all.slice(i + 18, i + 44))
    // O CNPJ pode ter letras de verdade: elas são tentadas depois dos números.
    for (const middle of new Set([toDigits(issuer), issuer])) if (isKey(head + middle + tail)) return head + middle + tail
  }
  return null
}

export function isKey(key: string): boolean {
  if (!/^[1-5]\d{3}(0[1-9]|1[0-2])[A-Z0-9]{12}\d\d65\d{22}$/.test(key)) return false
  if (checkDigit(key.slice(0, 43)) !== key[43]) return false
  const series = Number(key.slice(22, 25))
  if (series >= 920 && series <= 969) return true // CPF no lugar do CNPJ
  return issuerFits(key)
}

function issuerFits(key: string): boolean {
  const cnpj = key.slice(6, 20)
  return checkDigit(cnpj.slice(0, 12)) === cnpj[12] && checkDigit(cnpj.slice(0, 13)) === cnpj[13]
}

/** Módulo 11 com pesos de 2 a 9, da direita para a esquerda, como no servidor. */
function checkDigit(text: string): string {
  let sum = 0
  for (let i = 0; i < text.length; i++) sum += (text.charCodeAt(text.length - 1 - i) - 48) * (2 + (i % 8))
  const rest = sum % 11
  return rest > 1 ? String(11 - rest) : '0'
}

/** Uma leitura: 44 caracteres, com "?" nos ilegíveis, e as posições que vale conferir no papel. */
export interface Reading {
  key: string
  doubts: number[]
}
export const isSure = (r: Reading) => !r.doubts.length && isKey(r.key)

/** O que falta para a chave valer, em palavras de quem está com o cupom na mão. */
export function problemOf(key: string): string {
  if (key.includes('?')) return 'Toque nos espaços em vermelho e escolha o que está impresso no cupom.'
  if (isKey(key)) return ''
  if (key.slice(20, 22) !== '65') return 'O 6º grupo precisa começar com 65, o código da NFC-e.'
  if (!/^(0[1-9]|1[0-2])$/.test(key.slice(4, 6))) return 'O 2º grupo começa com o mês da compra, de 01 a 12.'
  const series = Number(key.slice(22, 25))
  if (!(series >= 920 && series <= 969) && !issuerFits(key)) return 'O CNPJ da loja, do 2º ao 5º grupo, tem um número errado. Compare com o alto do cupom.'
  return 'Ainda há um número errado. Compare cada grupo com o cupom.'
}

/** O único valor que fecha a chave quando só falta uma posição. */
export function solve(key: string, at: number): string | null {
  const fits = [...'0123456789'].filter((c) => isKey(key.slice(0, at) + c + key.slice(at + 1)))
  return fits.length === 1 ? fits[0]! : null
}

/**
 * Rascunho para a pessoa completar, a partir dos caracteres lidos e da certeza de
 * cada um, de 0 a 100. Só serve quando todos os 44 lugares foram achados.
 */
export function draftOf(symbols: { text: string; confidence: number }[]): Reading | null {
  const all = symbols.filter((s) => /^[A-Z0-9]$/i.test(s.text)).map((s) => ({ ...s, text: s.text.toUpperCase() }))
  if (all.length !== 44) return null
  const doubts = new Set<number>()
  const key = all.map(({ text, confidence }, i) => {
    const digit = toDigits(text)
    if (confidence < 85 || digit !== text) doubts.add(i)
    return /\d/.test(digit) ? digit : '?'
  }).join('')
  if (key.slice(20, 22) !== '65') return null
  // Se o leitor teve certeza de tudo e mesmo assim errou, os menos certos vão na frente.
  if (!doubts.size) all.map((s, i) => [s.confidence, i] as const).sort((a, b) => a[0] - b[0]).slice(0, 4).forEach(([, i]) => doubts.add(i))
  return doubts.size > 24 ? null : { key, doubts: [...doubts].sort((a, b) => a - b) }
}

/** Como no cupom: grupos de quatro. */
export const groupKey = (key: string) => key.replace(/(.{4})(?=.)/g, '$1 ')
