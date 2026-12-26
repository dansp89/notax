<script setup lang="ts">
import { computed } from 'vue'
import { UiCombobox } from '@notax/ui'
import AppIcon, { type IconName } from '../components/AppIcon.vue'
import { selectWorkspace, session, workspace } from '../lib/session'

const links = computed(() => {
  const all: { name: string; label: string; icon: IconName }[] = [
    { name: 'home', label: 'Início', icon: 'home' },
    { name: 'capture', label: 'Capturar', icon: 'scan' },
    { name: 'documents', label: 'Cupons', icon: 'receipt' },
    { name: 'periods', label: 'Fechamentos', icon: 'calendar' },
  ]
  if (workspace.value && ['owner', 'admin'].includes(workspace.value.role)) all.push({ name: 'audit', label: 'Auditoria', icon: 'history' })
  if (session.user?.systemRole === 'develop') all.push({ name: 'develop', label: 'Instalação', icon: 'shield' })
  return [...all, { name: 'settings', label: 'Configurações', icon: 'settings' as const }]
})
const options = computed(() => session.workspaces.map((w) => ({ value: w.id, label: w.name })))
const selected = computed({ get: () => session.workspaceId, set: selectWorkspace })
</script>

<template>
  <UiCombobox v-model="selected" label="Workspace" hide-label :options="options" />
  <nav aria-label="Menu" class="grid gap-1">
    <RouterLink
      v-for="link in links"
      :key="link.name"
      v-slot="{ href, navigate, isExactActive }"
      :to="{ name: link.name }"
      custom
    >
      <a
        :href="href"
        :aria-current="isExactActive || $route.meta.parent === link.name ? 'page' : undefined"
        class="flex min-h-12 items-center gap-3 rounded-xl px-3 font-medium text-muted transition active:scale-[.98] hover:bg-line/40 hover:text-ink focus-visible:outline-2 focus-visible:outline-brand aria-[current]:bg-brand/12 aria-[current]:text-brand"
        @click="navigate"
      >
        <AppIcon :name="link.icon" />{{ link.label }}
      </a>
    </RouterLink>
  </nav>
  <div class="mt-auto min-w-0 border-t border-line pt-4">
    <p class="truncate font-medium">{{ session.user?.name }}</p>
    <p class="truncate text-sm text-muted">{{ session.user?.email }}</p>
  </div>
</template>
