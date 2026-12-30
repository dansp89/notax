<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import AppIcon from '../components/AppIcon.vue'
import WorkspaceBadge from '../components/WorkspaceBadge.vue'
import { roleLabels } from '../lib/labels'
import { selectWorkspace, session, workspace } from '../lib/session'

/** A partir daqui, procurar pelo nome é mais rápido que rolar a lista. */
const SEARCHABLE = 6

const id = useId()
const root = useTemplateRef('root')
const button = useTemplateRef<HTMLElement>('button')
const panel = useTemplateRef('panel')
const search = useTemplateRef('search')
const open = ref(false)
const query = ref('')
const active = ref(0)
const normalize = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const several = computed(() => session.workspaces.length > 1)
const filtered = computed(() => session.workspaces.filter((w) => normalize(w.name).includes(normalize(query.value.trim()))))
watch(query, () => (active.value = 0))
watch([active, open], async () => {
  await nextTick()
  panel.value?.querySelectorAll('[role=option]')[active.value]?.scrollIntoView({ block: 'nearest' })
})

async function show() {
  query.value = ''
  active.value = Math.max(0, session.workspaces.findIndex((w) => w.id === session.workspaceId))
  open.value = true
  await nextTick()
  // No celular, o campo abriria o teclado por cima da lista.
  const target = search.value && matchMedia('(pointer: fine)').matches ? search.value : panel.value
  target?.focus({ preventScroll: true })
}
function close() {
  open.value = false
  button.value?.focus({ preventScroll: true })
}
function choose(workspaceId?: string) {
  if (!workspaceId) return
  close()
  selectWorkspace(workspaceId)
}
function onKey(event: KeyboardEvent) {
  if (!open.value) return
  const last = filtered.value.length - 1
  if (event.key === 'ArrowDown') active.value = active.value >= last ? 0 : active.value + 1
  else if (event.key === 'ArrowUp') active.value = active.value <= 0 ? Math.max(0, last) : active.value - 1
  else if (event.key === 'Enter') choose(filtered.value[active.value]?.id)
  else if (event.key === 'Escape') close()
  else return
  event.preventDefault() // Esc fecha só a lista, não a gaveta em volta
}
const outside = (event: Event) => {
  if (open.value && !root.value?.contains(event.target as Node)) open.value = false
}
onMounted(() => ['pointerdown', 'focusin'].forEach((t) => document.addEventListener(t, outside)))
onBeforeUnmount(() => ['pointerdown', 'focusin'].forEach((t) => document.removeEventListener(t, outside)))
</script>

<template>
  <div v-if="workspace" ref="root" class="relative" @keydown="onKey">
    <component
      :is="several ? 'button' : 'div'"
      ref="button"
      :type="several ? 'button' : undefined"
      :aria-haspopup="several ? 'listbox' : undefined"
      :aria-expanded="several ? open : undefined"
      :title="workspace.name"
      class="flex min-h-13 w-full items-center gap-2.5 rounded-xl bg-black/15 p-1.5 text-left text-ink focus-visible:outline-2 focus-visible:outline-white"
      :class="several && 'cursor-pointer transition hover:bg-black/25 active:scale-[.98] aria-expanded:bg-black/25'"
      @click="several && (open ? close() : show())"
    >
      <WorkspaceBadge :workspace="workspace" class="!size-10 !rounded-lg [&:not(img)]:!bg-surface" />
      <span class="min-w-0 flex-1">
        <span class="sr-only">Workspace em uso: </span>
        <span class="line-clamp-2 text-sm leading-tight font-semibold break-words">{{ workspace.name }}</span>
      </span>
      <svg v-if="several" viewBox="0 0 24 24" class="mr-1 size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m8 9 4-4 4 4M8 15l4 4 4-4" /></svg>
    </component>

    <div v-if="open" class="menu-popover page-enter absolute inset-x-0 top-full z-20 mt-1.5 overflow-hidden rounded-xl border border-line bg-surface text-ink shadow-bar">
      <div v-if="session.workspaces.length >= SEARCHABLE" class="border-b border-line p-1.5">
        <input
          ref="search"
          v-model="query"
          type="text"
          role="combobox"
          aria-label="Procurar workspace"
          aria-expanded="true"
          aria-autocomplete="list"
          :aria-controls="`${id}-list`"
          :aria-activedescendant="filtered.length ? `${id}-${active}` : undefined"
          placeholder="Procurar"
          autocomplete="off"
          class="min-h-10 w-full rounded-lg bg-canvas px-3 text-base text-ink placeholder:text-muted focus:outline-2 focus:outline-brand"
        />
      </div>
      <ul
        :id="`${id}-list`"
        ref="panel"
        role="listbox"
        tabindex="-1"
        aria-label="Trocar de workspace"
        :aria-activedescendant="filtered.length ? `${id}-${active}` : undefined"
        class="max-h-[min(20rem,45dvh)] overflow-y-auto overscroll-contain p-1.5 outline-none"
      >
        <li
          v-for="(w, i) in filtered"
          :id="`${id}-${i}`"
          :key="w.id"
          role="option"
          :aria-selected="w.id === session.workspaceId"
          class="flex min-h-12 cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5"
          :class="i === active && 'bg-canvas'"
          @mousemove="active = i"
          @mousedown.prevent
          @click="choose(w.id)"
        >
          <WorkspaceBadge :workspace="w" class="!size-8 !rounded-lg text-xs" />
          <span class="min-w-0 flex-1 text-sm leading-tight">
            <span class="line-clamp-2 break-words" :class="w.id === session.workspaceId && 'font-semibold'">{{ w.name }}</span>
            <!-- Quem administra a instalação entra em todos: o papel não diria nada. -->
            <span v-if="!session.user?.systemRole" class="block text-xs text-muted">{{ roleLabels[w.role] }}</span>
          </span>
          <AppIcon v-if="w.id === session.workspaceId" name="check" class="!size-5 text-brand" />
        </li>
        <li v-if="!filtered.length" role="presentation" class="px-2 py-3 text-sm text-muted">Nenhum workspace encontrado</li>
      </ul>
    </div>
  </div>
</template>
