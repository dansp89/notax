import { createRouter, createWebHistory } from 'vue-router'
import { setUnauthenticatedHandler } from './lib/api'
import { confirmAction } from './lib/dialog'
import { discardAll, hasChanges } from './lib/saving'
import { clearSession, loadAccess, loadSession, session } from './lib/session'
import { platform } from './lib/platform'
import { preloadCode, preloadData } from './lib/warm'
import { captureLinkToken } from './modules/auth/linkToken'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      // Prefixo próprio: com '/', este layout seria escolhido no lugar da página inicial.
      path: '/conta',
      redirect: { name: 'login' },
      component: () => import('./layouts/AuthLayout.vue'),
      children: [
        { path: '/entrar', name: 'login', component: () => import('./modules/auth/LoginPage.vue'), meta: { guest: true } },
        { path: '/setup', name: 'setup', component: () => import('./modules/auth/SetupPage.vue'), meta: { guest: true } },
        { path: '/cadastro', name: 'register', component: () => import('./modules/auth/RegisterPage.vue'), meta: { guest: true } },
        { path: '/servidor', name: 'server', component: () => import('./modules/auth/ServerPage.vue'), meta: { open: true } },
        { path: '/recuperar-acesso', name: 'forgot', component: () => import('./modules/auth/ForgotPage.vue'), meta: { open: true } },
        { path: '/redefinir-senha', name: 'reset', component: () => import('./modules/auth/ResetPage.vue'), meta: { open: true } },
        { path: '/convite', name: 'invite', component: () => import('./modules/auth/InvitePage.vue'), meta: { open: true } },
        { path: '/confirmar-email', name: 'verify', component: () => import('./modules/auth/VerifyPage.vue'), meta: { open: true } },
        { path: '/confirmar-novo-email', name: 'verify-change', component: () => import('./modules/auth/VerifyPage.vue'), props: { change: true }, meta: { open: true } },
      ],
    },
    {
      path: '/',
      component: () => import('./layouts/AppLayout.vue'),
      children: [
        { path: '', name: 'home', component: () => import('./modules/home/HomePage.vue'), meta: { title: 'Início', detail: true } },
        { path: 'capturar', name: 'capture', component: () => import('./modules/capture/CapturePage.vue'), meta: { title: 'Capturar nota', scoped: true } },
        { path: 'cupons', name: 'documents', component: () => import('./modules/documents/DocumentsPage.vue'), meta: { title: 'Cupons', scoped: true } },
        { path: 'cupons/:id', name: 'document', component: () => import('./modules/documents/DocumentPage.vue'), props: true, meta: { title: 'Nota', detail: true, wide: true, parent: 'documents' } },
        { path: 'contabilidade', name: 'periods', component: () => import('./modules/accounting/PeriodsPage.vue'), meta: { title: 'Meses', scoped: true } },
        { path: 'contabilidade/meses/:id', name: 'period', component: () => import('./modules/accounting/PeriodPage.vue'), props: true, meta: { title: 'Mês', detail: true, wide: true, parent: 'periods', scoped: true } },
        { path: 'contabilidade/entregas', name: 'deliveries', component: () => import('./modules/accounting/DeliveriesPage.vue'), meta: { title: 'Entregas ao contador', scoped: true } },
        { path: 'contabilidade/metricas', name: 'metrics', component: () => import('./modules/metrics/MetricsPage.vue'), meta: { title: 'Métricas', scoped: true } },
        { path: 'workspaces', name: 'workspaces', component: () => import('./modules/workspaces/WorkspacesPage.vue'), meta: { title: 'Workspaces' } },
        { path: 'workspaces/novo', name: 'workspace-new', component: () => import('./modules/workspaces/NewWorkspacePage.vue'), meta: { title: 'Novo workspace', parent: 'workspaces' } },
        { path: 'workspaces/:id/:tab?', name: 'workspace', component: () => import('./modules/workspaces/WorkspacePage.vue'), props: true, meta: { title: 'Workspace', detail: true, parent: 'workspaces' } },
        { path: 'usuarios', name: 'users', component: () => import('./modules/users/UsersPage.vue'), meta: { title: 'Usuários' } },
        { path: 'usuarios/novo', name: 'user-new', component: () => import('./modules/users/NewUserPage.vue'), meta: { title: 'Cadastrar usuário', parent: 'users', develop: true } },
        { path: 'usuarios/:id', name: 'user', component: () => import('./modules/users/UserPage.vue'), props: true, meta: { title: 'Usuário', detail: true, parent: 'users', develop: true } },
        { path: 'instalacao/:tab?/:sub?', name: 'develop', component: () => import('./modules/platform/InstallationPage.vue'), props: true, meta: { title: 'Instalação', develop: true } },
        { path: 'perfil/:tab?', name: 'profile', component: () => import('./modules/profile/ProfilePage.vue'), props: true, meta: { title: 'Meu perfil' } },
        // Endereços anteriores.
        { path: 'fechamentos/:id?', redirect: (to) => (to.params.id ? { name: 'period', params: { id: to.params.id } } : { name: 'periods' }) },
        { path: 'configuracoes/:rest(.*)*', redirect: { name: 'profile' } },
        { path: 'auditoria', redirect: { name: 'workspaces' } },
        { path: 'develop', redirect: { name: 'develop' } },
      ],
    },
    {
      path: '/contador',
      component: () => import('./layouts/PortalLayout.vue'),
      meta: { open: true },
      children: [
        { path: '', name: 'portal', component: () => import('./modules/portal/PortalPage.vue') },
        { path: 'notas/:id', name: 'portal-document', component: () => import('./modules/portal/PortalDocumentPage.vue'), props: true },
      ],
    },
    { path: '/:path(.*)*', redirect: { name: 'home' } },
  ],
})

/** Trocar de aba na mesma tela mantém o que foi digitado; sair dela, não. */
router.beforeEach(async (to, from) => {
  if (!hasChanges.value || !session.user || (to.name === from.name && to.params.id === from.params.id)) return true
  return confirmAction({ title: 'Sair sem salvar?', text: 'As alterações desta tela serão perdidas.', confirm: 'Sair sem salvar', danger: true }, async () => discardAll())
})

router.beforeEach(async (to) => {
  if (captureLinkToken(to.hash)) return { path: to.path, hash: '', replace: true }
  if (to.name === 'server') return platform.native ? true : { name: 'home' }
  if (platform.native && !platform.native.server) return { name: 'server' }
  if (to.name === 'forgot') return (await loadAccess()).passwordResetEnabled ? true : { name: 'login' }
  if (to.meta.open) return true
  if (!session.loaded) {
    // O código, os dados e a sessão chegam juntos, e não um depois do outro.
    preloadCode(to)
    preloadData(to)
    await loadSession()
  }
  if (session.user) return to.meta.guest || (to.meta.develop && !session.user.systemRole) ? { name: 'home' } : true
  const { required, registrationEnabled } = await loadAccess()
  if (required) return to.name === 'setup' ? true : { name: 'setup' }
  if (to.name === 'register' && !registrationEnabled) return { name: 'login' }
  return to.meta.guest && to.name !== 'setup' ? true : { name: 'login' }
})

setUnauthenticatedHandler(() => {
  if (!session.user) return
  clearSession()
  if (!router.currentRoute.value.meta.open) void router.push({ name: 'login' })
})
