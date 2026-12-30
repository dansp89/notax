<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiButton } from '@notax/ui'
import { isKey, problemOf, solve, type Reading } from './findKey'

/** Os 44 caracteres da chave, um por espaço. Os duvidosos vêm em vermelho; qualquer um pode ser trocado. */
const props = defineProps<{ reading: Reading }>()
const emit = defineEmits<{ confirm: [key: string]; cancel: [] }>()

const chars = ref([...props.reading.key.padEnd(44, '?').slice(0, 44)])
const doubts = ref(new Set(props.reading.doubts))
const at = ref(props.reading.doubts[0] ?? -1)
const letters = ref(false)

const key = computed(() => chars.value.join(''))
const valid = computed(() => isKey(key.value))
const problem = computed(() => problemOf(key.value))
/** Só o CNPJ pode ter letras. */
const allowsLetters = computed(() => at.value >= 6 && at.value < 18)
const options = computed(() => (letters.value && allowsLetters.value ? [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'] : [...'1234567890']))
/** Uma dica só quando resta uma dúvida: com outra por resolver, ela enganaria. */
const hint = computed(() => (doubts.value.size === 1 && doubts.value.has(at.value) ? solve(key.value, at.value) : null))
const about = computed(() => `Nota nº ${Number(key.value.slice(25, 34))}, série ${Number(key.value.slice(22, 25))}, de ${key.value.slice(4, 6)}/20${key.value.slice(2, 4)}`)

function pick(i: number) {
  at.value = i
  letters.value = /[A-Z]/.test(chars.value[i]!)
}

function put(c: string) {
  if (at.value < 0) return
  chars.value[at.value] = c
  doubts.value.delete(at.value)
  const next = [...doubts.value].sort((a, b) => a - b)
  if (next.length) pick(next.find((i) => i > at.value) ?? next[0]!)
}

function type(e: KeyboardEvent) {
  if (e.ctrlKey || e.metaKey || e.altKey || at.value < 0) return
  const c = e.key.toUpperCase()
  if (/^\d$/.test(c) || (/^[A-Z]$/.test(c) && allowsLetters.value)) put(c)
  else if (e.key === 'ArrowLeft') pick(Math.max(0, at.value - 1))
  else if (e.key === 'ArrowRight') pick(Math.min(43, at.value + 1))
  else return
  e.preventDefault()
}

function look(i: number) {
  if (i === at.value) return doubts.value.has(i) ? 'bg-[#b4123a] text-white' : 'bg-brand text-on-brand'
  return doubts.value.has(i) ? 'bg-danger/15 text-danger' : 'text-ink hover:bg-line/60'
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4" @keydown="type">
    <p class="text-sm" :class="valid ? 'text-success' : 'text-muted'" role="status">
      <template v-if="!valid">{{ problem }}</template>
      <template v-else-if="doubts.size">A chave fecha. Confira no cupom os caracteres em vermelho.</template>
      <template v-else>{{ about }}. Para trocar um caractere, toque nele.</template>
    </p>
    <div class="grid grid-cols-3 gap-x-3 gap-y-2" role="group" aria-label="Chave de acesso">
      <div v-for="g in 11" :key="g" class="grid grid-cols-4 rounded-xl bg-surface p-0.5 shadow-card">
        <button
          v-for="i in 4"
          :key="i"
          type="button"
          :aria-pressed="(g - 1) * 4 + i - 1 === at"
          :aria-label="`Posição ${(g - 1) * 4 + i}: ${chars[(g - 1) * 4 + i - 1] === '?' ? 'ilegível' : chars[(g - 1) * 4 + i - 1]}${doubts.has((g - 1) * 4 + i - 1) ? ', conferir' : ''}`"
          class="h-11 cursor-pointer rounded-lg font-mono text-lg transition focus-visible:outline-2 focus-visible:outline-brand"
          :class="look((g - 1) * 4 + i - 1)"
          @click="pick((g - 1) * 4 + i - 1)"
        >
          {{ chars[(g - 1) * 4 + i - 1] }}
        </button>
      </div>
    </div>
    <div v-if="at >= 0" class="grid grid-cols-1 gap-2">
      <p v-if="hint" class="text-sm text-muted">Pela conta da chave, aqui só cabe o <strong class="text-success">{{ hint }}</strong>.</p>
      <div class="grid gap-1.5" :class="options.length > 10 ? 'grid-cols-7' : 'grid-cols-5'" role="group" aria-label="Trocar por">
        <button
          v-for="c in options"
          :key="c"
          type="button"
          class="h-12 cursor-pointer rounded-xl border bg-surface text-lg transition active:scale-95 focus-visible:outline-2 focus-visible:outline-brand"
          :class="c === hint ? 'border-success text-success' : 'border-line text-ink'"
          @click="put(c)"
        >
          {{ c }}
        </button>
      </div>
      <button v-if="allowsLetters" type="button" class="min-h-11 cursor-pointer justify-self-start rounded-lg text-sm text-brand" @click="letters = !letters">{{ letters ? 'Usar números' : 'O CNPJ tem letras?' }}</button>
    </div>
    <div class="actions">
      <UiButton type="button" :disabled="!valid" @click="emit('confirm', key)">Usar esta chave</UiButton>
      <UiButton type="button" variant="secondary" @click="emit('cancel')">Cancelar</UiButton>
    </div>
  </div>
</template>
