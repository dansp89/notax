import { ref, watch } from 'vue'
import { ApiError, dataUrl } from './api'
import { session } from './session'

/** Foto da conta aberta, pronta para exibir. Vazia quando não há foto. */
export const avatar = ref('')

watch(
  () => session.user?.avatarId,
  async (id) => {
    if (!id) return void (avatar.value = '')
    try {
      const url = await dataUrl('/auth/me/avatar')
      // Outra conta ou outra foto pode ter entrado enquanto esta chegava.
      if (session.user?.avatarId === id) avatar.value = url
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (session.user?.avatarId === id) avatar.value = '' // sem conexão, ficam as iniciais
    }
  },
  { immediate: true },
)

/** Primeira letra do primeiro e do último nome. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/)
  return [words[0], words.length > 1 ? words.at(-1) : ''].map((w) => [...(w ?? '')][0] ?? '').join('').toLocaleUpperCase('pt-BR')
}
