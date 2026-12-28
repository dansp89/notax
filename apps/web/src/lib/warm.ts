import type { RouteLocationNormalized, RouteLocationResolved, Router } from 'vue-router'
import { one, all, onChange, prefetch, type Source } from './live'
import { metricsPath, readView } from './metrics'
import { resumeWorkspace, session } from './session'

const document_ = (id: string) => one(`/nfce/documents/${encodeURIComponent(id)}`)
const member = (id: string) => session.workspaces.find((w) => w.id === id)?.role
const manages = (id = session.workspaceId) => ['owner', 'admin'].includes(member(id) ?? '')
const people = (id: string) => [all(`/workspaces/${id}/members`), ...(member(id) === 'owner' ? [all(`/workspaces/${id}/invites`)] : [])]

/** O que cada tela pede ao abrir. Um endereço a menos aqui só faz a tela esperar por ele. */
function sources(to: { name?: unknown; params: Record<string, string | string[]>; query?: Record<string, unknown> }): Source<unknown>[] {
  const id = String(to.params.id ?? '')
  const period = encodeURIComponent(id)
  if (['home', 'documents', 'document', 'periods', 'period', 'metrics', 'deliveries'].includes(String(to.name)) && !session.workspaceId) return []
  switch (to.name) {
    case 'home':
      return [one('/fiscal-periods?limit=1'), one('/nfce/documents?limit=5')]
    case 'documents':
      return [one('/nfce/documents'), one('/fiscal-periods?limit=100')]
    case 'document':
      return [document_(id)]
    case 'periods':
      return [one('/fiscal-periods')]
    case 'period':
      return [one(`/fiscal-periods/${period}`), one(`/fiscal-periods/${period}/summary`), one(`/accounting/packages?periodId=${id}`), ...(manages() ? [one(`/shares?periodId=${id}`)] : [])]
    case 'metrics':
      return [one(metricsPath(readView(to.query ?? {}))), one('/accounting/metrics/options')]
    case 'deliveries':
      return [one('/accounting/packages'), ...(manages() ? [one('/shares')] : [])]
    case 'workspace':
      return people(id)
    case 'users':
      return session.user?.systemRole ? [one('/platform/users')] : session.workspaceId ? people(session.workspaceId) : []
    case 'user':
      return session.user?.systemRole ? [one(`/platform/users/${period}`)] : []
    case 'develop':
      return session.user?.systemRole ? [one('/platform/settings')] : []
    case 'profile':
      return [all('/auth/sessions')]
    default:
      return []
  }
}

/** Na abertura da página: pede os dados da tela junto com a sessão, e não depois dela. */
export function preloadData(to: RouteLocationNormalized) {
  if (resumeWorkspace()) prefetch(...sources(to))
}

/** Baixa o código das telas do endereço sem esperar que ele abra. */
export function preloadCode(to: RouteLocationNormalized | RouteLocationResolved) {
  for (const record of to.matched) {
    const page = record.components?.default
    if (typeof page === 'function') void (page as () => Promise<unknown>)().catch(() => {})
  }
}

/** Partes de telas que o roteador não conhece. */
const parts = [
  () => import('../modules/users/MembersCard.vue'),
  () => import('../modules/workspaces/DistributionCard.vue'),
  () => import('../modules/workspaces/PdfOptionsCard.vue'),
  () => import('../modules/audit/AuditList.vue'),
]
const adminParts = [() => import('../modules/platform/EmailServerCard.vue'), () => import('../modules/platform/EmailTemplatesCard.vue'), () => import('../modules/platform/DemoCard.vue')]

/** Adianta o detalhe das primeiras notas ou meses de uma lista. */
export const prefetchDocuments = (items: { id: string }[]) => prefetch(...items.slice(0, 8).map((d) => document_(d.id)))
export const prefetchPeriods = (items: { id: string }[]) => prefetch(...items.slice(0, 4).flatMap((p) => sources({ name: 'period', params: { id: p.id } })))

const idle = (run: () => void) => ('requestIdleCallback' in window ? requestIdleCallback(run, { timeout: 2000 }) : setTimeout(run, 300))

/**
 * Deixa pronto o que a pessoa deve abrir em seguida: as telas do menu ao entrar e
 * depois de cada alteração, e qualquer outra quando ela aponta ou toca no link.
 */
export function startWarming(router: Router) {
  const main = ['home', 'documents', 'periods', 'metrics', 'deliveries', 'users', 'develop']
  const data = () => session.user && !session.offline && prefetch(...main.flatMap((name) => sources({ name, params: {} })))
  idle(() => {
    data()
    if ((navigator as { connection?: { saveData?: boolean } }).connection?.saveData) return
    for (const record of router.getRoutes()) if (!record.meta.guest && !record.meta.open) preloadCode(router.resolve(record.name ? { name: record.name, params: { id: 'x' } } : '/'))
    for (const part of session.user?.systemRole ? [...parts, ...adminParts] : parts) void part().catch(() => {})
  })

  let timer: ReturnType<typeof setTimeout> | undefined
  const offChange = onChange(() => {
    clearTimeout(timer)
    timer = setTimeout(data, 1500) // um lote de fotos altera várias vezes seguidas
  })

  let dwell: ReturnType<typeof setTimeout> | undefined
  function aim(event: Event) {
    const link = event.target instanceof Element ? event.target.closest('a') : null
    clearTimeout(dwell)
    if (!link?.href || link.target || link.origin !== location.origin) return
    const go = () => {
      const to = router.resolve(link.pathname + link.search)
      preloadCode(to)
      prefetch(...sources(to))
    }
    // Passar o ponteiro pela lista não busca tudo; tocar já é intenção de abrir.
    if (event.type === 'pointerover') dwell = setTimeout(go, 50)
    else go()
  }
  const kinds = ['pointerover', 'pointerdown', 'focusin'] as const
  for (const k of kinds) addEventListener(k, aim, { passive: true })
  return {
    data,
    stop() {
      offChange()
      clearTimeout(timer)
      clearTimeout(dwell)
      for (const k of kinds) removeEventListener(k, aim)
    },
  }
}
