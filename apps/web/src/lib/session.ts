import { computed, reactive } from 'vue'
import { api, ApiError, listAll, setApiWorkspace, type AuthResult, type User, type Workspace } from './api'

const WORKSPACE_KEY = 'notax:workspace'

export const session = reactive({
  user: null as User | null,
  loaded: false,
  workspaces: [] as Workspace[],
  workspaceId: '',
})

export const workspace = computed(() => session.workspaces.find((w) => w.id === session.workspaceId))

export async function loadSession() {
  try {
    session.user = await api<User>('GET', '/auth/me')
    await loadWorkspaces()
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 401) throw e
    clearSession()
  }
  session.loaded = true
}

let setupDone = false
/** Uma instalação concluída não volta atrás: depois disso, não consulta de novo. */
export async function setupRequired(): Promise<boolean> {
  if (!setupDone) setupDone = !(await api<{ required: boolean }>('GET', '/setup')).required
  return !setupDone
}

export async function loadWorkspaces() {
  session.workspaces = await listAll<Workspace>('/workspaces')
  const wanted = session.workspaceId || localStorage.getItem(WORKSPACE_KEY)
  selectWorkspace(session.workspaces.find((w) => w.id === wanted)?.id ?? session.workspaces[0]?.id ?? '')
}

export function selectWorkspace(id: string) {
  session.workspaceId = id
  setApiWorkspace(id)
  localStorage.setItem(WORKSPACE_KEY, id)
}

export async function authenticate(path: '/auth/login' | '/auth/register' | '/setup', body: Record<string, string>) {
  const result = await api<AuthResult>('POST', path, body)
  session.user = result.user
  await loadWorkspaces()
  session.loaded = true
}

export function clearSession() {
  session.user = null
  session.workspaces = []
  session.workspaceId = ''
  setApiWorkspace('')
}
