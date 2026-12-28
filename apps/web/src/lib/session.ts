import { computed, reactive } from 'vue'
import { api, ApiError, listAll, setApiWorkspace, type AuthResult, type User, type Workspace } from './api'
import { forget } from './live'
import { platform } from './platform'

const WORKSPACE_KEY = 'notax:workspace'

export const session = reactive({
  user: null as User | null,
  loaded: false,
  workspaces: [] as Workspace[],
  workspaceId: '',
  /** Aplicativo aberto com os dados guardados, sem falar com o servidor. */
  offline: false,
})

export const workspace = computed(() => session.workspaces.find((w) => w.id === session.workspaceId))

export async function loadSession() {
  const { native } = platform
  if (!native || native.token) {
    try {
      const [user, workspaces] = await Promise.all([api<User>('GET', '/auth/me'), listAll<Workspace>('/workspaces')])
      session.user = user
      setWorkspaces(workspaces)
      await saveProfile()
      session.offline = false
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.status === 401) clearSession()
      // Sem conexão, o aplicativo abre com os últimos dados da conta.
      else if (!(await restoreProfile())) throw e
    }
  }
  session.loaded = true
}

/** Atualiza os dados exibidos e os que o aplicativo guarda para abrir sem conexão. */
export async function setUser(user: User) {
  session.user = user
  await saveProfile()
}

const saveProfile = async () =>
  platform.native?.setProfile(JSON.stringify({ user: session.user, workspaces: session.workspaces }))

async function restoreProfile(): Promise<boolean> {
  const saved = await platform.native?.profile()
  if (!saved) return false
  const { user, workspaces } = JSON.parse(saved) as { user: User; workspaces: Workspace[] }
  session.user = user
  session.offline = true
  setWorkspaces(workspaces)
  return true
}

/** O que a tela de entrada oferece; a conta develop decide em Instalação. */
export const access = reactive({ required: false, registrationEnabled: false, passwordResetEnabled: false, showServer: true })
export async function loadAccess() {
  return Object.assign(access, await api<typeof access>('GET', '/setup'))
}

export async function loadWorkspaces() {
  setWorkspaces(await listAll<Workspace>('/workspaces'))
  await saveProfile()
}

/** Volta ao último workspace antes de saber se ele ainda existe. A lista, ao chegar, confirma ou troca. */
export function resumeWorkspace(): boolean {
  const { native } = platform
  const last = localStorage.getItem(WORKSPACE_KEY)
  if (!last || (native && !native.token)) return false
  session.workspaceId = last
  setApiWorkspace(last)
  return true
}

function setWorkspaces(workspaces: Workspace[]) {
  session.workspaces = workspaces
  const wanted = session.workspaceId || localStorage.getItem(WORKSPACE_KEY)
  selectWorkspace(workspaces.find((w) => w.id === wanted)?.id ?? workspaces[0]?.id ?? '')
}

export function selectWorkspace(id: string) {
  session.workspaceId = id
  setApiWorkspace(id)
  localStorage.setItem(WORKSPACE_KEY, id)
}

export async function authenticate(path: '/auth/login' | '/auth/register' | '/setup' | '/invites/accept', body: Record<string, string>) {
  const { native } = platform
  const result = await api<AuthResult>('POST', path, native ? { ...body, clientType: 'mobile' } : body)
  if (native) await native.setToken(result.token ?? '')
  session.user = result.user
  session.offline = false
  await loadWorkspaces()
  session.loaded = true
}

export async function logout() {
  try {
    await api('POST', '/auth/logout')
  } catch (e) {
    // Sem conexão, o aplicativo ainda precisa esquecer a conta neste aparelho.
    if (!platform.native || !(e instanceof ApiError) || e.status !== 0) throw e
  }
  clearSession()
}

export function clearSession() {
  forget()
  session.user = null
  session.workspaces = []
  session.workspaceId = ''
  setApiWorkspace('')
  void platform.native?.setToken('')
  void platform.native?.setProfile(null)
}

/** Confere se há um NotaX no endereço e passa a usá-lo. A sessão pertence ao servidor anterior. */
export async function changeServer(address: string) {
  const url = serverOrigin(address)
  if (!url) throw new ApiError(400, 'INVALID_SERVER', 'Informe um endereço válido, como notas.suaempresa.com.br.')
  let found = false
  try {
    const res = await fetch(`${url}/api/v1/setup`, { signal: AbortSignal.timeout(15_000) })
    found = typeof ((await res.json()) as { required?: unknown }).required === 'boolean'
  } catch {
    // Endereço errado, sem conexão ou certificado inválido: o sistema não diz qual.
  }
  if (!found) throw new ApiError(0, 'SERVER_NOT_FOUND', 'Não encontramos o NotaX neste endereço. Confira o endereço e sua conexão.')
  clearSession()
  session.loaded = false
  await platform.native?.setServer(url)
}

/** Aceita o endereço sem "https://" e ignora caminhos. Conexão sem HTTPS não é permitida. */
export function serverOrigin(address: string): string | null {
  const text = address.trim()
  try {
    const url = new URL(/^[a-z]+:\/\//i.test(text) ? text : `https://${text}`)
    return text && url.protocol === 'https:' ? url.origin : null
  } catch {
    return null
  }
}
