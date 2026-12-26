<script setup lang="ts">
import { computed } from 'vue'
import { UiCombobox } from '@notax/ui'
import { selectWorkspace, session } from '../lib/session'

const links = [
  { to: { name: 'home' }, label: 'Início', icon: 'M3 11 12 4l9 7v9h-6v-6H9v6H3z' },
  { to: { name: 'capture' }, label: 'Capturar', icon: 'M4 8V4h4M16 4h4v4M20 16v4h-4M8 20H4v-4M8 12h8' },
  { to: { name: 'documents' }, label: 'Cupons', icon: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6' },
  { to: { name: 'periods' }, label: 'Fechamentos', icon: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4M9 15l2 2 4-4' },
  { to: { name: 'settings' }, label: 'Configurações', icon: 'M4 7h10m4 0h2M4 17h2m4 0h10M14 4v6M10 14v6' },
]
const options = computed(() => session.workspaces.map((w) => ({ value: w.id, label: w.name })))
const selected = computed({ get: () => session.workspaceId, set: selectWorkspace })
</script>

<template>
  <div class="min-h-dvh md:grid md:grid-cols-[15rem_minmax(0,1fr)]">
    <aside class="flex items-center gap-4 border-b border-line bg-surface p-4 md:flex-col md:items-stretch md:border-r md:border-b-0">
      <div class="flex items-center gap-2.5">
        <img src="/favicon.svg" alt="" class="size-8" />
        <span class="text-lg font-bold">NotaX</span>
      </div>
      <UiCombobox v-model="selected" label="Workspace" hide-label :options="options" class="ml-auto w-48 md:ml-0 md:w-full" />
      <nav
        aria-label="Principal"
        class="fixed inset-x-0 bottom-0 z-10 flex border-t border-line bg-surface pb-[env(safe-area-inset-bottom)] md:static md:flex-col md:gap-1 md:border-0 md:pb-0"
      >
        <RouterLink
          v-for="link in links"
          :key="link.label"
          :to="link.to"
          class="flex min-h-14 flex-auto flex-col items-center justify-center gap-1 text-xs font-medium text-muted focus-visible:outline-2 focus-visible:outline-brand md:min-h-11 md:flex-none md:flex-row md:justify-start md:gap-3 md:rounded-lg md:px-3 md:text-sm md:hover:bg-canvas"
          exact-active-class="!text-brand md:bg-canvas"
        >
          <svg viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="link.icon" /></svg>
          {{ link.label }}
        </RouterLink>
      </nav>
    </aside>
    <main class="mx-auto w-full max-w-3xl px-4 pt-6 pb-24 md:px-8 md:py-10">
      <!-- Trocar de workspace recria a página: dados de um nunca aparecem no outro. -->
      <RouterView v-slot="{ Component }">
        <component :is="Component" :key="session.workspaceId" />
      </RouterView>
    </main>
  </div>
</template>
