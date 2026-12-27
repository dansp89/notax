import { api, type DocumentDetail } from './api'

const INTERVAL = 2_000
const LIMIT = 45_000
const PARALLEL = 4
let following = 0
const waiting: (() => void)[] = []

/**
 * Acompanha a consulta à SEFAZ e avisa a cada leitura da nota. Para quando ela
 * termina, quando demora demais ou quando a tela é fechada. A consulta em si corre
 * no servidor e não depende desta espera.
 */
export async function followLookup(id: string, show: (detail: DocumentDetail) => void, signal: AbortSignal): Promise<void> {
  // A SEFAZ é consultada uma nota por vez: em um lote, acompanhar todas juntas só repetiria pedidos.
  if (following >= PARALLEL) await new Promise<void>((next) => waiting.push(next))
  else following++
  try {
    await follow(id, show, signal)
  } finally {
    const next = waiting.shift()
    if (next) next()
    else following--
  }
}

async function follow(id: string, show: (detail: DocumentDetail) => void, signal: AbortSignal): Promise<void> {
  const limit = Date.now() + LIMIT
  while (!signal.aborted) {
    let detail: DocumentDetail
    try {
      detail = await api<DocumentDetail>('GET', `/nfce/documents/${encodeURIComponent(id)}`)
    } catch {
      return // a nota já está salva; os dados aparecem na próxima vez que for aberta
    }
    if (signal.aborted) return
    show(detail)
    if (detail.lookup?.status !== 'pending' || Date.now() > limit) return
    await new Promise((r) => setTimeout(r, INTERVAL))
  }
}
