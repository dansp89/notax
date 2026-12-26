<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { UiCombobox } from '@notax/ui'
import AppIcon, { type IconName } from '../components/AppIcon.vue'
import UserAvatar from '../components/UserAvatar.vue'
import WorkspaceBadge from '../components/WorkspaceBadge.vue'
import { selectWorkspace, session, workspace } from '../lib/session'

const manager = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const develop = computed(() => session.user?.systemRole === 'develop')
type Link = { name: string; label: string; icon: IconName }
/** Notas e Contabilidade são do workspace em uso. Gestão e Sistema não dependem dele. */
const groups = computed(() => {
  const list: { title: string; links: Link[] }[] = [
    {
      title: 'Notas',
      links: [
        { name: 'home', label: 'Início', icon: 'home' },
        { name: 'capture', label: 'Capturar', icon: 'scan' },
        { name: 'documents', label: 'Cupons', icon: 'receipt' },
      ],
    },
    {
      title: 'Contabilidade',
      links: [
        { name: 'periods', label: 'Meses', icon: 'calendar' },
        { name: 'deliveries', label: 'Entregas', icon: 'send' },
      ],
    },
    {
      title: 'Gestão',
      links: [{ name: 'workspaces', label: 'Workspaces', icon: 'building' }, ...(develop.value || manager.value ? [{ name: 'users', label: 'Usuários', icon: 'users' as const }] : [])],
    },
  ]
  if (develop.value) list.push({ title: 'Sistema', links: [{ name: 'develop', label: 'Instalação', icon: 'settings' }] })
  return list
})
const route = useRoute()
const current = computed(() => route.meta.parent ?? route.name)
const options = computed(() => session.workspaces.map((w) => ({ value: w.id, label: w.name })))
const selected = computed({ get: () => session.workspaceId, set: selectWorkspace })
</script>

<template>
  <div class="flex items-end gap-2">
    <WorkspaceBadge v-if="workspace" :workspace="workspace" class="!size-12" />
    <UiCombobox v-model="selected" class="min-w-0 flex-1" label="Workspace em uso" :options="options" />
  </div>
  <nav aria-label="Menu" class="grid gap-4">
    <div v-for="group in groups" :key="group.title" role="group" :aria-label="group.title" class="grid gap-0.5">
      <p aria-hidden="true" class="px-3 pb-1 text-xs font-semibold text-muted">{{ group.title }}</p>
      <RouterLink v-for="link in group.links" :key="link.name" v-slot="{ href, navigate }" :to="{ name: link.name }" custom>
        <a
          :href="href"
          :aria-current="current === link.name ? 'page' : undefined"
          class="flex min-h-11 items-center gap-3 rounded-xl px-3 font-medium text-ink transition active:scale-[.98] hover:bg-line/40 hover:text-ink focus-visible:outline-2 focus-visible:outline-brand aria-[current]:bg-brand/12 aria-[current]:text-brand"
          @click="navigate"
        >
          <AppIcon :name="link.icon" />{{ link.label }}
        </a>
      </RouterLink>
    </div>
  </nav>
  <div class="mt-auto border-t border-line pt-3">
    <RouterLink
      :to="{ name: 'profile' }"
      :aria-current="current === 'profile' ? 'page' : undefined"
      class="flex min-h-14 items-center gap-3 rounded-xl px-2 py-1.5 transition active:scale-[.98] hover:bg-line/40 focus-visible:outline-2 focus-visible:outline-brand aria-[current]:bg-brand/12"
    >
      <UserAvatar />
      <span class="min-w-0 flex-1">
        <span class="sr-only">Meu perfil: </span>
        <span class="block truncate font-medium">{{ session.user?.name }}</span>
        <span class="block truncate text-sm text-muted">{{ session.user?.email }}</span>
      </span>
      <AppIcon name="next" class="!size-5 text-muted" />
    </RouterLink>
  </div>
</template>
