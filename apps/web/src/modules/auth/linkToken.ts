import { ref } from 'vue'

/** Segredo recebido por link de e-mail. Fica somente em memória. */
export const linkToken = ref('')

/**
 * Captura o segredo do fragmento. Deve ocorrer na guarda de navegação: se a URL
 * original chegasse ao vue-router, ele a regravaria no histórico do navegador.
 */
export function captureLinkToken(hash: string): boolean {
  const token = new URLSearchParams(hash.slice(1)).get('token')
  if (token === null) return false
  linkToken.value = token
  return true
}
