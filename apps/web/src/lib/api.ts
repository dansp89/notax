import type { components } from '@notax/contracts'

type Schemas = components['schemas']
export type User = Schemas['User']
export type Workspace = Schemas['Workspace']
export type Member = Schemas['Member']
export type Session = Schemas['Session']
export type Role = Schemas['Role']
export type DocumentSummary = Schemas['DocumentSummary']
export type DocumentDetail = Schemas['DocumentDetail']
export type DocumentFile = Schemas['DocumentFile']
export type HistoryEntry = Schemas['HistoryEntry']
export type AuditLog = Schemas['AuditLog']
export type FiscalPeriod = Schemas['FiscalPeriod']
export type FiscalPeriodReview = Schemas['FiscalPeriodReview']
export type AccountingPackage = Schemas['AccountingPackage']
export type FiscalPeriodSummary = Schemas['FiscalPeriodSummary']
export type Share = Schemas['Share']
export type ShareCreated = Schemas['ShareCreated']
export type ShareAccess = Schemas['ShareAccess']
export type ShareOpened = Schemas['ShareOpened']
export type ShareCodeSent = Schemas['ShareCodeSent']
export type SharedPackage = Schemas['SharedPackage']
export type SharedDocument = Schemas['SharedDocument']
export type SharedDocumentDetail = Schemas['SharedDocumentDetail']
export type PlatformSetting = Schemas['PlatformSetting']
export type PlatformUser = Schemas['PlatformUser']
export type ImportResult = Schemas['ImportResult']
export type CaptureResult = components['responses']['Capture']['content']['application/json']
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

let workspaceId = ''
export function setApiWorkspace(id: string) {
  workspaceId = id
}

async function request(method: string, path: string, body?: unknown): Promise<Response> {
  const headers: Record<string, string> = {}
  if (workspaceId) headers['X-Workspace-Id'] = workspaceId
  const form = body instanceof FormData
  if (body !== undefined && !form) headers['Content-Type'] = 'application/json'
  try {
    return await fetch(`/api/v1${path}`, {
      method,
      headers,
      body: form ? body : body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Sem conexão com o servidor. Tente novamente.')
  }
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  return read<T>(await request(method, path, body))
}

/** Baixa um arquivo privado: a autorização vai na requisição, nunca em uma URL. */
export async function download(path: string, fileName: string) {
  const res = await request('GET', path)
  if (!res.ok) return read<void>(res)
  const url = URL.createObjectURL(await res.blob())
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

async function read<T>(res: Response): Promise<T> {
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
