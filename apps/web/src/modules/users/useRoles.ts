import { reactive } from 'vue'
import { useSave } from '../../lib/saving'
import type { useAction } from '../../lib/useAction'

interface Member {
  id: string
  role: string
}

/** Papéis escolhidos na lista, aplicados só ao salvar. `reload` traz o que ficou valendo. */
export function useRoles<T extends Member>(members: () => T[], action: ReturnType<typeof useAction>, patch: (m: T, role: string) => Promise<unknown>, reload: () => Promise<unknown>) {
  const drafts = reactive<Record<string, string>>({})
  const roleOf = (m: T) => drafts[m.id] ?? m.role
  const changed = () => members().filter((m) => roleOf(m) !== m.role)
  const discard = () => {
    for (const id of Object.keys(drafts)) delete drafts[id]
  }
  useSave({
    dirty: () => changed().length > 0,
    discard,
    save: () =>
      action.run(async () => {
        try {
          for (const m of changed()) await patch(m, roleOf(m))
        } finally {
          await reload() // o que falhou continua pendente
        }
        discard()
      }),
  })
  return { roleOf, setRole: (m: T, role: string) => void (drafts[m.id] = role) }
}
