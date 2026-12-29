<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon, { type IconName } from '../components/AppIcon.vue'
import BrandMark from '../components/BrandMark.vue'
import IconButton from '../components/IconButton.vue'
import SaveBar from '../components/SaveBar.vue'
import ThemeToggle from '../components/ThemeToggle.vue'
import { keyboardOpen } from '../lib/keyboard'
import { hasChanges } from '../lib/saving'
import { session, workspace } from '../lib/session'
import { startWarming } from '../lib/warm'
import SideMenu from './SideMenu.vue'

const route = useRoute()
const drawer = useTemplateRef('drawer')
const tabs: { name: string; label: string; icon: IconName }[] = [
  { name: 'home', label: 'Início', icon: 'home' },
  { name: 'documents', label: 'Cupons', icon: 'receipt' },
  { name: 'capture', label: 'Capturar', icon: 'scan' },
  { name: 'periods', label: 'Meses', icon: 'calendar' },
  { name: 'profile', label: 'Perfil', icon: 'user' },
]
/** O brilho do menu acompanha o ponteiro. */
function glow(event: PointerEvent) {
  const panel = event.currentTarget as HTMLElement
  const box = panel.getBoundingClientRect()
  panel.style.setProperty('--x', `${event.clientX - box.left}px`)
  panel.style.setProperty('--y', `${event.clientY - box.top}px`)
}
const router = useRouter()
let warming: ReturnType<typeof startWarming> | undefined
onMounted(() => (warming = startWarming(router)))
onBeforeUnmount(() => warming?.stop())
watch(() => session.workspaceId, () => warming?.data())
watch(() => [route.fullPath, session.workspaceId], () => drawer.value?.close())
</script>

<template>
  <div class="min-h-dvh md:pl-64">
    <aside class="menu-panel fixed inset-y-0 left-0 z-20 hidden w-64 flex-col gap-5 px-4 pt-4 md:flex" @pointermove="glow">
      <BrandMark />
      <SideMenu />
    </aside>

    <header class="sticky top-0 z-10 bg-canvas/85 pt-(--safe-top) backdrop-blur-lg">
      <div class="mx-auto flex h-16 w-full items-center gap-1 px-2 md:px-6" :class="route.meta.wide ? 'max-w-7xl' : 'max-w-4xl'">
        <RouterLink v-if="route.meta.parent" v-slot="{ navigate }" :to="{ name: route.meta.parent }" custom>
          <IconButton icon="back" label="Voltar" @click="navigate" />
        </RouterLink>
        <IconButton v-else icon="menu" label="Abrir menu" class="md:hidden" aria-haspopup="dialog" @click="drawer?.showModal()" />
        <!-- Uma tela de item pode ocupar a barra com o próprio título. -->
        <div id="page-heading" class="peer min-w-0 px-2 has-[*]:flex-1" />
        <div class="min-w-0 flex-1 px-2 peer-has-[*]:hidden">
          <component :is="route.meta.detail ? 'p' : 'h1'" class="truncate text-xl leading-tight font-bold tracking-tight">{{ route.meta.title }}</component>
          <p v-if="route.meta.scoped && workspace" class="truncate text-sm text-muted">{{ workspace.name }}</p>
        </div>
        <ThemeToggle />
      </div>
    </header>

    <main class="mx-auto w-full px-4 pt-2 pb-[calc(7.5rem+var(--safe-bottom))] md:px-8 md:pb-12" :class="route.meta.wide ? 'max-w-7xl' : 'max-w-4xl'">
      <!-- Trocar de workspace recria a página: dados de um nunca aparecem no outro. -->
      <RouterView v-slot="{ Component }">
        <component :is="Component" :key="session.workspaceId" class="page-enter" />
      </RouterView>
      <div v-if="hasChanges" class="h-28 md:h-20" />
    </main>
    <SaveBar />

    <nav v-show="!keyboardOpen" aria-label="Principal" class="fixed inset-x-3 bottom-[max(1.25rem,var(--safe-bottom))] z-10 mx-auto flex max-w-md rounded-3xl border border-line bg-surface px-1.5 shadow-bar select-none md:hidden">
      <RouterLink
        v-for="t in tabs"
        :key="t.name"
        :to="{ name: t.name }"
        :aria-current="route.name === t.name || route.meta.parent === t.name ? 'page' : undefined"
        class="group flex min-h-16 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl text-xs font-medium text-muted transition active:scale-95 focus-visible:outline-2 focus-visible:outline-brand aria-[current]:text-brand"
      >
        <span
          class="grid place-items-center transition"
          :class="t.name === 'capture' ? '-mt-6 size-14 rounded-2xl bg-brand text-on-brand shadow-float' : 'h-8 w-14 rounded-full group-aria-[current]:bg-brand/12'"
        >
          <AppIcon :name="t.icon" />
        </span>
        {{ t.label }}
      </RouterLink>
    </nav>

    <!-- O elemento nativo cuida do foco, da tecla Esc e do fundo inerte. -->
    <dialog ref="drawer" aria-label="Menu" class="menu-panel drawer md:hidden" @pointermove="glow" @click.self="drawer?.close()">
      <div class="flex h-full flex-col gap-5 px-4 pt-[calc(1rem+var(--safe-top))]">
        <div class="flex items-center justify-between">
          <BrandMark />
          <IconButton icon="close" label="Fechar menu" @click="drawer?.close()" />
        </div>
        <SideMenu />
      </div>
    </dialog>
  </div>
</template>
