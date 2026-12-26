import type { PlatformUser } from '../../lib/api'

/** Situação da conta, com as mesmas regras do filtro da API. */
export function userStatus(u: Pick<PlatformUser, 'suspendedAt' | 'emailVerified'>): { label: string; tone: 'brand' | 'neutral' | 'danger' } {
  if (u.suspendedAt) return { label: 'Suspensa', tone: 'danger' }
  return u.emailVerified ? { label: 'Ativa', tone: 'brand' } : { label: 'Aguardando acesso', tone: 'neutral' }
}
