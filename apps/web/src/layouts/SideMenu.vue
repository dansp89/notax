<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppIcon, { type IconName } from '../components/AppIcon.vue'
import PoweredBy from '../components/PoweredBy.vue'
import { session, workspace } from '../lib/session'
import { VERSION } from '../version'
import WorkspaceSwitcher from './WorkspaceSwitcher.vue'

defineOptions({ inheritAttrs: false })
/** `mini`: só os ícones das telas. O nome aparece ao apontar e para leitores de tela. */
defineProps<{ mini?: boolean }>()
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
</script>

<template>
  <WorkspaceSwitcher v-if="!mini" />
  <!-- Só a lista rola: a marca, o perfil e o workspace em uso ficam sempre à vista. -->
  <div v-bind="$attrs" class="min-h-0 flex-1 overflow-y-auto overscroll-contain pb-3" :class="mini ? '-mx-3 [scrollbar-width:none] px-3' : '-mx-4 px-4'">
    <nav ref="nav" aria-label="Menu" class="relative grid" :class="mini ? 'gap-2' : 'gap-4'">
      <span
        v-if="marker.height"
        aria-hidden="true"
        class="absolute inset-x-0 top-0 rounded-xl bg-surface shadow-card motion-safe:transition-transform motion-safe:duration-300 motion-safe:ease-out"
        :style="{ height: `${marker.height}px`, transform: `translateY(${marker.top}px)` }"
      />
      <div v-for="group in groups" :key="group.title" role="group" :aria-label="group.title" class="grid gap-0.5" :class="mini && 'border-ink/20 not-first-of-type:border-t not-first-of-type:pt-2'">
        <p v-if="!mini" aria-hidden="true" class="px-3 pb-1 text-xs font-semibold text-muted">{{ group.title }}</p>
        <RouterLink v-for="link in group.links" :key="link.name" v-slot="{ href, navigate }" :to="{ name: link.name }" custom>
          <a
            :href="href"
            :aria-current="current === link.name ? 'page' : undefined"
            :title="mini ? link.label : undefined"
            class="group relative flex min-h-11 items-center gap-3 rounded-xl px-3 font-medium text-ink transition active:scale-[.98] not-aria-[current]:hover:bg-surface/12 focus-visible:outline-2 focus-visible:outline-ink aria-[current]:text-brand"
            @click="navigate"
          >
            <AppIcon :name="link.icon" class="motion-safe:transition-transform motion-safe:group-hover:scale-115 motion-safe:group-hover:-rotate-6" />
            <span :class="mini ? 'sr-only' : 'truncate motion-safe:transition-transform motion-safe:group-hover:translate-x-1'">{{ link.label }}</span>
          </a>
        </RouterLink>
      </div>
    </nav>
  </div>
  <footer class="flex shrink-0 items-center gap-2 border-t border-ink/20 px-1 pt-2.5 pb-[calc(0.625rem+var(--safe-bottom))] text-xs text-muted" :class="mini ? 'justify-center' : 'justify-between'">
    <PoweredBy v-if="!mini" class="whitespace-nowrap" />
    <span class="tabular-nums" :title="`Versão ${VERSION}`">v{{ VERSION }}</span>
  </footer>
</template>
