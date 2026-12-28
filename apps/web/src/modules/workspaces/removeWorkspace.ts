import { api, type Workspace } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { countNotes } from '../../lib/labels'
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
