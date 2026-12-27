import type { components } from '@notax/contracts'
import { platform } from './platform'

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
export type PlatformUserDetail = Schemas['PlatformUserDetail']
export type NfeDistribution = Schemas['NfeDistribution']
export type NfePending = Schemas['NfePending']
export type Invite = Schemas['Invite']
export type OpenedInvite = Schemas['OpenedInvite']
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

export interface RequestOptions {
  /** Workspace da operação, quando não é o que está aberto. */
  workspaceId?: string
  idempotencyKey?: string
}

async function request(method: string, path: string, body?: unknown, options: RequestOptions = {}): Promise<Response> {
  const headers: Record<string, string> = {}
  const scope = options.workspaceId ?? workspaceId
  if (scope) headers['X-Workspace-Id'] = scope
  if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey
  const raw = body instanceof FormData || body instanceof Blob
  if (body !== undefined && !raw) headers['Content-Type'] = 'application/json'
  const { native } = platform
  if (native?.token) headers['Authorization'] = `Bearer ${native.token}`
  try {
    return await fetch(`${native?.server ?? ''}/api/v1${path}`, {
      method,
      headers,
      body: raw ? body : body === undefined ? undefined : JSON.stringify(body),
      // Em rede móvel, uma conexão pode ficar parada sem nunca falhar.
      signal: native && AbortSignal.timeout(60_000),
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Sem conexão com o servidor. Tente novamente.')
  }
}

export async function api<T = void>(method: string, path: string, body?: unknown, options?: RequestOptions): Promise<T> {
  return read<T>(await request(method, path, body, options))
}

/** Resposta textual de um endpoint que não retorna JSON, como HTML da SEFAZ. */
export async function apiText(method: string, path: string, body?: unknown, options?: RequestOptions): Promise<string> {
  const res = await request(method, path, body, options)
  if (!res.ok) return read<string>(res)
  try {
    return await res.text()
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Sem conexão com o servidor. Tente novamente.')
  }
}

/** Baixa um arquivo privado: a autorização vai na requisição, nunca em uma URL. */
export async function download(path: string, fileName: string) {
  const res = await request('GET', path)
  if (!res.ok) return read<void>(res)
  await platform.saveFile(await blob(res), fileName)
}

/** Arquivo privado como URL "data:". Funciona também no aplicativo, que se identifica por cabeçalho. */
export async function dataUrl(path: string): Promise<string> {
  const res = await request('GET', path)
  if (!res.ok) return read<string>(res)
  const file = await blob(res)
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as string)
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

async function blob(res: Response): Promise<Blob> {
  try {
    return await res.blob()
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'O download foi interrompido. Tente novamente.')
  }
}

async function read<T>(res: Response): Promise<T> {
  let data: unknown
  let text: string
  try {
    text = await res.text()
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Sem conexão com o servidor. Tente novamente.')
  }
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
