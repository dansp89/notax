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

function isKey(key: string): boolean {
  if (!/^[1-5]\d{3}(0[1-9]|1[0-2])[A-Z0-9]{12}\d\d65\d{22}$/.test(key)) return false
  if (checkDigit(key.slice(0, 43)) !== key[43]) return false
  const series = Number(key.slice(22, 25))
  if (series >= 920 && series <= 969) return true // CPF no lugar do CNPJ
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

/** Como no cupom: grupos de quatro. */
export const groupKey = (key: string) => key.replace(/(.{4})(?=.)/g, '$1 ')
