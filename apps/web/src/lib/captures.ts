import { ref, watch } from 'vue'
import { api, ApiError, type CaptureResult, type ImportResult } from './api'
import { fromBase64 } from './base64'
import { platform, type NativePlatform, type PendingCapture } from './platform'
import { loadSession, session } from './session'
import { ulid } from './ulid'

/**
 * Fila de capturas do aplicativo. Cada captura é gravada no aparelho antes de
 * ser enviada e só sai de lá quando o servidor confirma. O ULID da captura é a
 * chave de idempotência: repetir um envio cuja resposta se perdeu não duplica.
 */
export const pending = ref<PendingCapture[]>([])

/** Quanto a tela espera pela resposta. Depois disso, o envio segue sem prender a pessoa. */
const PATIENCE = 3_000
const FIRST_DELAY = 5_000
const MAX_DELAY = 5 * 60_000
let failures = 0
let timer: ReturnType<typeof setTimeout> | undefined
let running: Promise<void> | undefined
let again = false

const listeners = new Set<(result: CaptureResult) => void>()
/** Avisa a cada nota aceita pelo servidor. Devolve a função que cancela o aviso. */
export function onSent(listener: (result: CaptureResult) => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** Guarda a captura e tenta enviá-la. Uma recusa imediata é informada e não fica na fila. */
export async function capture(type: PendingCapture['type'], content: string, name = ''): Promise<void> {
  const native = platform.native!
  const id = ulid()
  await native.captures.add(
    { id, server: native.server, userId: session.user!.id, workspaceId: session.workspaceId, type, name, createdAt: new Date().toISOString(), error: '' },
    content,
  )
  await Promise.race([syncCaptures(), new Promise((r) => setTimeout(r, PATIENCE))])
  const refused = pending.value.find((c) => c.id === id && c.error)
  if (!refused) return
  await discard(id)
  throw new ApiError(422, 'CAPTURE_REFUSED', refused.error)
}

export async function discard(id: string) {
  await platform.native!.captures.remove(id)
  await refresh()
}

export async function retry(id: string) {
  await platform.native!.captures.setError(id, '')
  await syncCaptures()
}

/** Envia o que está na fila. Chamadas simultâneas compartilham o mesmo envio. */
export async function syncCaptures(): Promise<void> {
  again = true
  running ??= (async () => {
    try {
      while (again) {
        again = false
        await drain()
      }
    } finally {
      running = undefined
    }
  })()
  await running
}

async function refresh() {
  const { native } = platform
  pending.value = native && session.user ? await native.captures.list(native.server, session.user.id) : []
}

async function drain() {
  clearTimeout(timer)
  await refresh()
  const { native } = platform
  let retryLater = false
  for (const item of pending.value.filter((c) => !c.error)) {
    if (!native?.token || session.user?.id !== item.userId || native.server !== item.server) break
    try {
      const result = await send(native, item)
      await native.captures.remove(item.id)
      failures = 0
      for (const listener of listeners) listener(result)
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (isTemporary(e.status)) {
        retryLater = true
        // Um erro do servidor pode ser só desta captura; os demais impediriam todas.
        if (e.status >= 500) continue
        break
      }
      await native.captures.setError(item.id, e.message)
    }
  }
  await refresh()
  if (retryLater) timer = setTimeout(() => void syncCaptures(), Math.min(FIRST_DELAY * 2 ** failures++, MAX_DELAY))
}

const isTemporary = (status: number) => [0, 401, 408, 429].includes(status) || status >= 500

async function send(native: NativePlatform, item: PendingCapture): Promise<CaptureResult> {
  const content = await native.captures.content(item.id)
  const options = { workspaceId: item.workspaceId, idempotencyKey: item.id }
  if (item.type !== 'xml') return api<CaptureResult>('POST', '/nfce/captures', { type: item.type, value: content }, options)
  const form = new FormData()
  form.append('files', new Blob([fromBase64(content)], { type: 'application/xml' }), item.name)
  const { results } = await api<{ results: ImportResult[] }>('POST', '/nfce/import/xml', form, options)
  const result = results[0]
  if (result?.document && result.outcome) return { outcome: result.outcome, document: result.document }
  throw new ApiError(422, result?.error?.code ?? 'UNKNOWN', result?.error?.message ?? 'Não foi possível importar.')
}

/** Mantém a fila andando enquanto o aplicativo está aberto. */
export function startCaptureSync() {
  watch(() => session.user?.id, () => void syncCaptures(), { immediate: true })
  platform.native?.onWake(async () => {
    failures = 0
    if (session.offline) await loadSession().catch(() => {}) // continua com os dados guardados
    await syncCaptures()
  })
}
