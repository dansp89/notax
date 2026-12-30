<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { canPull, resist, TRIGGER } from '../lib/pull'

/** `refresh` devolve false quando não foi possível atualizar. */
const props = defineProps<{ disabled: boolean; refresh: () => Promise<boolean> }>()

const pulled = ref(0)
const holding = ref(false)
const state = ref<'idle' | 'busy' | 'failed'>('idle')
let start: { x: number; y: number } | undefined
let timer: ReturnType<typeof setTimeout> | undefined

function down(e: TouchEvent) {
  start = undefined
  if (props.disabled || state.value === 'busy' || e.touches.length !== 1 || !canPull(e.target)) return
  start = { x: e.touches[0]!.clientX, y: e.touches[0]!.clientY }
}
function move(e: TouchEvent) {
  if (!start) return
  const x = e.touches[0]!.clientX - start.x, y = e.touches[0]!.clientY - start.y
  if (e.touches.length !== 1) return cancel()
  if (!holding.value) {
    if (Math.abs(x) < 8 && Math.abs(y) < 8) return
    if (y <= Math.abs(x) || window.scrollY > 0) return cancel()
    holding.value = true
    state.value = 'idle'
    clearTimeout(timer)
  }
  if (e.cancelable) e.preventDefault()
  const before = pulled.value
  pulled.value = resist(y)
  if (before < TRIGGER && pulled.value >= TRIGGER) navigator.vibrate?.(12)
}
function cancel() {
  start = undefined
  holding.value = false
  pulled.value = 0
}
async function up() {
  const go = holding.value && pulled.value >= TRIGGER
  cancel()
  if (!go) return
  state.value = 'busy'
  // Curto demais, o giro pareceria um defeito.
  const [ok] = await Promise.all([props.refresh().catch(() => false), new Promise((r) => setTimeout(r, 500))])
  state.value = ok ? 'idle' : 'failed'
  if (!ok) timer = setTimeout(() => (state.value = 'idle'), 3_000)
}

onMounted(() => {
  window.addEventListener('touchstart', down, { passive: true })
  window.addEventListener('touchmove', move, { passive: false })
  window.addEventListener('touchend', up)
  window.addEventListener('touchcancel', cancel)
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  window.removeEventListener('touchstart', down)
  window.removeEventListener('touchmove', move)
  window.removeEventListener('touchend', up)
  window.removeEventListener('touchcancel', cancel)
})
</script>

<template>
  <div
    class="pointer-events-none fixed inset-x-0 top-[calc(var(--safe-top)+3.25rem)] z-20 flex justify-center"
    :class="!holding && 'transition-[translate,opacity] duration-200'"
    :style="{ translate: `0 ${state === 'idle' ? pulled - 24 : 20}px`, opacity: state === 'idle' ? Math.min(1, pulled / 40) : 1 }"
    role="status"
  >
    <p v-if="state === 'failed'" class="rounded-full border border-danger/40 bg-surface px-4 py-2 text-sm text-danger shadow-bar">Sem conexão. Não foi possível atualizar.</p>
    <span v-else class="grid size-10 place-items-center rounded-full border border-line bg-surface text-brand shadow-bar">
      <svg viewBox="0 0 24 24" class="size-5" :class="state === 'busy' && 'animate-spin'" :style="state === 'busy' ? undefined : { rotate: `${pulled * 3.5}deg` }" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M20 12a8 8 0 1 1-2.6-5.9" /><path d="M20.5 3v4.2h-4.2" />
      </svg>
      <span class="sr-only">{{ state === 'busy' ? 'Atualizando…' : '' }}</span>
    </span>
  </div>
</template>
