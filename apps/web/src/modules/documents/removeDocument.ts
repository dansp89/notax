import { api, type DocumentSummary } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { formatMoney, issuerLabel } from '../../lib/labels'

/** Pede confirmação e apaga a nota do NotaX. */
export function removeDocument(d: DocumentSummary) {
  const note = `${issuerLabel(d)}, nº ${d.number}${d.totalAmount ? `, ${formatMoney(d.totalAmount)}` : ''}`
  return confirmAction(
    { title: 'Apagar esta nota?', text: `${note}. Não dá para desfazer. Nada muda na SEFAZ.`, confirm: 'Apagar', danger: true },
    () => api('DELETE', `/nfce/documents/${encodeURIComponent(d.id)}`),
  )
}
