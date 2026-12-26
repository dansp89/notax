import { createRouter, createWebHistory } from 'vue-router'
import { setUnauthenticatedHandler } from './lib/api'
import { clearSession, loadSession, session, setupRequired } from './lib/session'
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
        { path: '/recuperar-acesso', name: 'forgot', component: () => import('./modules/auth/ForgotPage.vue'), meta: { open: true } },
        { path: '/redefinir-senha', name: 'reset', component: () => import('./modules/auth/ResetPage.vue'), meta: { open: true } },
        { path: '/confirmar-email', name: 'verify', component: () => import('./modules/auth/VerifyPage.vue'), meta: { open: true } },
      ],
    },
    {
      path: '/',
      component: () => import('./layouts/AppLayout.vue'),
      children: [
        { path: '', name: 'home', component: () => import('./modules/home/HomePage.vue') },
        { path: 'capturar', name: 'capture', component: () => import('./modules/capture/CapturePage.vue') },
        { path: 'cupons', name: 'documents', component: () => import('./modules/documents/DocumentsPage.vue') },
        { path: 'cupons/:id', name: 'document', component: () => import('./modules/documents/DocumentPage.vue'), props: true },
        { path: 'fechamentos', name: 'periods', component: () => import('./modules/accounting/PeriodsPage.vue') },
        { path: 'fechamentos/:id', name: 'period', component: () => import('./modules/accounting/PeriodPage.vue'), props: true },
        { path: 'auditoria', name: 'audit', component: () => import('./modules/audit/AuditPage.vue') },
        { path: 'develop', name: 'develop', component: () => import('./modules/platform/DevelopPage.vue'), meta: { develop: true } },
        { path: 'configuracoes', name: 'settings', component: () => import('./modules/settings/SettingsPage.vue') },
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

router.beforeEach(async (to) => {
  if (captureLinkToken(to.hash)) return { path: to.path, hash: '', replace: true }
  if (to.meta.open) return true
  if (!session.loaded) await loadSession()
  if (session.user) return to.meta.guest || (to.meta.develop && session.user.systemRole !== 'develop') ? { name: 'home' } : true
  if (await setupRequired()) return to.name === 'setup' ? true : { name: 'setup' }
  return to.meta.guest && to.name !== 'setup' ? true : { name: 'login' }
})

setUnauthenticatedHandler(() => {
  if (!session.user) return
  clearSession()
  if (!router.currentRoute.value.meta.open) void router.push({ name: 'login' })
})
