import { api, type Workspace } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { countNotes } from '../../lib/labels'
import { confirmEach } from '../../lib/selection'
import { loadWorkspaces } from '../../lib/session'

/** Só a develop apaga um workspace. Como não há volta, ela digita o nome dele. */
export function removeWorkspace(w: Workspace) {
  const notes = w.documentCount ? `${countNotes(w.documentCount)}, os meses, os pacotes e os links do contador serão apagados` : 'Os meses, os pacotes e os links do contador serão apagados'
  return confirmAction(
    { title: `Apagar ${w.name}?`, text: `${notes}. As contas das pessoas continuam existindo. Não dá para desfazer.`, confirm: 'Apagar tudo', danger: true, typed: w.name },
    async () => {
      await api('DELETE', `/workspaces/${encodeURIComponent(w.id)}`, { name: w.name })
      await loadWorkspaces()
    },
  )
}

/** O mesmo para vários. Tentar de novo depois de um erro continua de onde parou. */
export async function removeWorkspaces(list: Workspace[]) {
  if (list.length === 1) return removeWorkspace(list[0]!)
  const names = new Map(list.map((w) => [w.id, w.name]))
  const notes = list.reduce((sum, w) => sum + w.documentCount, 0)
  const done = await confirmEach(
    {
      title: `Apagar ${list.length} workspaces?`,
      text: `${[...names.values()].join(', ')}. ${countNotes(notes)}, os meses, os pacotes e os links do contador serão apagados. As contas das pessoas continuam existindo. Não dá para desfazer.`,
      confirm: 'Apagar tudo',
      danger: true,
      typed: `apagar ${list.length} workspaces`,
    },
    [...names.keys()],
    (id) => api('DELETE', `/workspaces/${encodeURIComponent(id)}`, { name: names.get(id) }),
  )
  await loadWorkspaces()
  return done
}
