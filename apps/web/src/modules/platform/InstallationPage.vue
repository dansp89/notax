<script setup lang="ts">
import type { Panel } from '../../components/PanelCards.vue'
import TabbedPanels from '../../components/TabbedPanels.vue'
import PlatformSettingsCard from './PlatformSettingsCard.vue'

defineProps<{ tab?: string }>()
const panel = (id: string, label: string, title: string, prefix: string): Panel => ({ id, label, cards: [{ is: PlatformSettingsCard, props: { title, prefix } }] })
const panels = [
  panel('acesso', 'Acesso', 'Contas, senhas e sessões', 'auth.'),
  { id: 'notas', label: 'Notas', cards: [{ is: PlatformSettingsCard, props: { title: 'Captura de notas', prefix: 'nfce.' } }, { is: PlatformSettingsCard, props: { title: 'Busca automática', prefix: 'nfe.' } }] },
  panel('contador', 'Contador', 'Links para o contador', 'share.'),
  panel('retencao', 'Retenção', 'Por quanto tempo guardar', 'retention.'),
]
</script>

<template><TabbedPanels :panels="panels" :tab="tab" label="Instalação" route="develop" /></template>
