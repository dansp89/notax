import { computed, ref } from 'vue'
import { api, type BulkResult } from './api'
import { confirmAction, notify, type Question } from './dialog'

/** Escolha de vários itens de uma lista: um a um ou todos os que atendem ao filtro. */
export function useSelection(ids: () => string[]) {
  const on = ref(false)
  const all = ref(false)
  const picked = ref(new Set<string>())
  /** Os escolhidos entre os que estão na tela. */
  const chosen = computed(() => (all.value ? ids() : ids().filter((id) => picked.value.has(id))))

  const reset = () => {
    all.value = false
    picked.value = new Set()
  }
  return {
    on,
    all,
    chosen,
    reset,
    has: (id: string) => all.value || picked.value.has(id),
    toggle(id: string) {
      const next = new Set(chosen.value)
      if (!next.delete(id)) next.add(id)
      all.value = false
      picked.value = next
    },
    toggleAll() {
      const next = !all.value
      reset()
      all.value = next
    },
    start: () => (on.value = true),
    stop() {
      on.value = false
      reset()
    },
  }
}
export type Selection = ReturnType<typeof useSelection>

/**
 * Ação em lote da API: conta, pergunta e executa. Se a lista mudar entre a pergunta e
 * a confirmação, a API recusa e nada acontece.
 */
export async function confirmBulk(path: string, body: Record<string, unknown>, question: (r: BulkResult) => Question, none: string) {
  const found = await api<BulkResult>('POST', path, { ...body, dryRun: true })
  if (!found.count) {
    await notify(none)
    return false
  }
  return confirmAction(question(found), () => api('POST', path, { ...body, expected: found.count }))
}

/** Pergunta uma vez e repete a ação para cada item, em ordem. Para no primeiro erro. */
export const confirmEach = (question: Question, ids: string[], action: (id: string) => Promise<unknown>) => {
  const left = [...ids]
  return confirmAction(question, async () => {
    while (left.length) {
      await action(left[0]!)
      left.shift() // tentar de novo continua de onde parou
    }
  })
}
