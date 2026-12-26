import type { components } from '@notax/contracts'

type Schemas = components['schemas']
export type User = Schemas['User']
export type Workspace = Schemas['Workspace']
export type Member = Schemas['Member']
export type Session = Schemas['Session']
export type Role = Schemas['Role']
export type AuthResult = components['responses']['Auth']['content']['application/json']
export interface Page<T> {
  items: T[]
  nextCursor: string | null
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message)
  }
}

let onUnauthenticated = () => {}
export function setUnauthenticatedHandler(handler: () => void) {
  onUnauthenticated = handler
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Sem conexão com o servidor. Tente novamente.')
  }
  const text = await res.text()
  let data: unknown
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    throw new ApiError(res.status, 'INVALID_RESPONSE', 'O servidor está indisponível. Tente novamente.')
  }
  if (!res.ok) {
    const e = (data as Partial<Schemas['Error']> | undefined)?.error
    if (e?.code === 'UNAUTHENTICATED') onUnauthenticated()
    throw new ApiError(res.status, e?.code ?? 'UNKNOWN', e?.message ?? 'O servidor está indisponível. Tente novamente.', e?.fields)
  }
  return data as T
}

/** Percorre todas as páginas de uma listagem. */
export async function listAll<T>(path: string): Promise<T[]> {
  const items: T[] = []
  let cursor: string | null = null
  do {
    const page: Page<T> = await api('GET', `${path}?limit=100${cursor ? `&cursor=${cursor}` : ''}`)
    items.push(...page.items)
    cursor = page.nextCursor
  } while (cursor)
  return items
}
