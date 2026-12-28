<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { UiCombobox } from '@notax/ui'
import AppIcon, { type IconName } from '../components/AppIcon.vue'
import UserAvatar from '../components/UserAvatar.vue'
import WorkspaceBadge from '../components/WorkspaceBadge.vue'
import { selectWorkspace, session, workspace } from '../lib/session'

const manager = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const develop = computed(() => !!session.user?.systemRole)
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
        { name: 'metrics', label: 'Métricas', icon: 'chart' },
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
const nav = useTemplateRef('nav')
const marker = ref({ top: 0, height: 0 })
/** Leva o destaque até o item atual. Fechada, a gaveta mede zero; o observador refaz a conta ao abrir. */
function place() {
  const link = nav.value?.querySelector<HTMLElement>('[aria-current]')
  marker.value = { top: link?.offsetTop ?? 0, height: link?.offsetHeight ?? 0 }
}
const observer = new ResizeObserver(place)
onMounted(() => nav.value && observer.observe(nav.value))
onBeforeUnmount(() => observer.disconnect())
watch([current, groups], async () => {
  await nextTick()
  place()
})

const options = computed(() => session.workspaces.map((w) => ({ value: w.id, label: w.name })))
const selected = computed({ get: () => session.workspaceId, set: selectWorkspace })
</script>

<template>
  <div class="flex items-end gap-2">
    <WorkspaceBadge v-if="workspace" :workspace="workspace" class="!size-12 [&:not(img)]:!bg-surface" />
    <UiCombobox v-model="selected" class="min-w-0 flex-1" label="Workspace em uso" :options="options" />
  </div>
  <!-- Só esta parte rola: a marca e o workspace em uso ficam sempre à vista. -->
  <div class="-mx-4 flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto overscroll-contain px-4 pb-[calc(1rem+var(--safe-bottom))]">
    <nav ref="nav" aria-label="Menu" class="relative grid gap-4">
      <span
        v-if="marker.height"
        aria-hidden="true"
        class="absolute inset-x-0 top-0 rounded-xl bg-surface shadow-card motion-safe:transition-transform motion-safe:duration-300 motion-safe:ease-out"
        :style="{ height: `${marker.height}px`, transform: `translateY(${marker.top}px)` }"
      />
      <div v-for="group in groups" :key="group.title" role="group" :aria-label="group.title" class="grid gap-0.5">
        <p aria-hidden="true" class="px-3 pb-1 text-xs font-semibold text-muted">{{ group.title }}</p>
        <RouterLink v-for="link in group.links" :key="link.name" v-slot="{ href, navigate }" :to="{ name: link.name }" custom>
          <a
            :href="href"
            :aria-current="current === link.name ? 'page' : undefined"
            class="group relative flex min-h-11 items-center gap-3 rounded-xl px-3 font-medium text-ink transition active:scale-[.98] not-aria-[current]:hover:bg-surface/25 focus-visible:outline-2 focus-visible:outline-ink aria-[current]:text-brand"
            @click="navigate"
          >
            <AppIcon :name="link.icon" class="motion-safe:transition-transform motion-safe:group-hover:scale-115 motion-safe:group-hover:-rotate-6" />
            <span class="motion-safe:transition-transform motion-safe:group-hover:translate-x-1">{{ link.label }}</span>
          </a>
        </RouterLink>
      </div>
    </nav>
    <div class="mt-auto border-t border-ink/20 pt-3">
      <RouterLink
        :to="{ name: 'profile' }"
        :aria-current="current === 'profile' ? 'page' : undefined"
        class="group flex min-h-14 items-center gap-3 rounded-xl px-2 py-1.5 transition active:scale-[.98] hover:bg-surface/25 focus-visible:outline-2 focus-visible:outline-ink aria-[current]:bg-surface/40"
      >
        <UserAvatar class="!bg-surface" />
        <span class="min-w-0 flex-1">
          <span class="sr-only">Meu perfil: </span>
          <span class="block truncate font-medium">{{ session.user?.name }}</span>
          <span class="block truncate text-sm text-muted">{{ session.user?.email }}</span>
        </span>
        <AppIcon name="next" class="!size-5 text-muted motion-safe:transition-transform motion-safe:group-hover:translate-x-1" />
      </RouterLink>
    </div>
  </div>
</template>
