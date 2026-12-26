<script setup lang="ts">
import type { Panel } from '../../components/PanelCards.vue'
import TabbedPanels from '../../components/TabbedPanels.vue'
import EmailCard from './EmailCard.vue'
import IdentityCard from './IdentityCard.vue'
import LeaveCard from './LeaveCard.vue'
import PasswordCard from './PasswordCard.vue'
import SessionsCard from './SessionsCard.vue'

defineProps<{ tab?: string }>()
const panels: Panel[] = [
  { id: 'dados', label: 'Dados', cards: [{ is: IdentityCard }, { is: LeaveCard }] },
  { id: 'email', label: 'E-mail', cards: [{ is: EmailCard }] },
  { id: 'senha', label: 'Senha', cards: [{ is: PasswordCard }] },
  { id: 'sessoes', label: 'Sessões', cards: [{ is: SessionsCard }] },
]
</script>

<template><TabbedPanels :panels="panels" :tab="tab" label="Meu perfil" route="profile" /></template>
