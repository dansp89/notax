<script setup lang="ts">
import { lazy } from '../../components/lazy'
import type { Panel } from '../../components/PanelCards.vue'
import TabbedPanels from '../../components/TabbedPanels.vue'
import PlatformSettingsCard from './PlatformSettingsCard.vue'
import { session } from '../../lib/session'
import { groups } from './settings'

const EmailServerCard = lazy(() => import('./EmailServerCard.vue'))
const EmailTemplatesCard = lazy(() => import('./EmailTemplatesCard.vue'))
const DemoCard = lazy(() => import('./DemoCard.vue'))
const PhotoReaderCard = lazy(() => import('./PhotoReaderCard.vue'))

defineProps<{ tab?: string; sub?: string }>()
const isDevelop = session.user?.systemRole === 'develop'
const panel = (id: string, label: string, title: string, keys: readonly string[]): Panel => ({ id, label, cards: [{ is: PlatformSettingsCard, props: { title, keys } }] })
const panels: Panel[] = [
  {
    id: 'acesso',
    label: 'Acesso',
    panels: [
      panel('cadastro', 'Cadastro e entrada', 'O que aparece na tela de entrada', groups.entry),
      panel('sessoes', 'Sessões', 'Por quanto tempo a pessoa continua conectada', groups.sessions),
      panel('pessoas', 'Workspaces', 'Entrada de pessoas nos workspaces', groups.people),
      panel('links', 'Links e convites', 'Validade dos links enviados por e-mail', groups.links),
    ],
  },
  {
    id: 'email',
    label: 'E-mail',
    panels: [
      // Por ele passam os links de senha de todos: só a develop o altera.
      ...(isDevelop ? [{ id: 'servidor', label: 'Servidor (SMTP)', cards: [{ is: EmailServerCard }] }] : []),
      { id: 'modelos', label: 'Modelos', cards: [{ is: EmailTemplatesCard }] },
    ],
  },
  {
    id: 'notas',
    label: 'Notas',
    panels: [
      panel('captura', 'Captura', 'Captura de notas', groups.capture),
      // Só a develop decide aonde as fotos vão e paga por isso.
      ...(isDevelop ? [{ id: 'fotos', label: 'Leitura por IA', cards: [{ is: PhotoReaderCard }] }] : []),
      panel('busca', 'Busca automática', 'Busca automática de NF-e', groups.distribution),
      panel('espaco', 'Espaço', 'Espaço em disco', groups.storage),
    ],
  },
  {
    id: 'contador',
    label: 'Contador',
    panels: [
      panel('acessos', 'Links', 'Links para o contador', groups.shareLinks),
      panel('codigos', 'Códigos', 'Código enviado por e-mail', groups.shareCodes),
      panel('portal', 'Sessão', 'Sessão no portal do contador', groups.shareSessions),
    ],
  },
  {
    id: 'limites',
    label: 'Limites',
    panels: [panel('contas', 'Contas', 'Limites de entrada e cadastro', groups.limitsAccess), panel('uso', 'Uso', 'Limites de uso por pessoa', groups.limitsUse)],
  },
  panel('retencao', 'Retenção', 'Por quanto tempo guardar', groups.retention),
  // Nem os superadministradores criam ou apagam o demo.
  ...(isDevelop ? [{ id: 'demo', label: 'Demo', cards: [{ is: DemoCard }] }] : []),
]
</script>

<template><TabbedPanels :panels="panels" :tab="tab" :sub="sub" label="Instalação" route="develop" /></template>
