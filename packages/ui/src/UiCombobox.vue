<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import type { ComboboxOption } from './types'

const props = defineProps<{ label: string; options: ComboboxOption[]; hideLabel?: boolean; disabled?: boolean }>()
const model = defineModel<string>({ required: true })

const id = useId()
const list = ref<HTMLUListElement>()
const open = ref(false)
const query = ref('')
const active = ref(0)

const normalize = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const selected = computed(() => props.options.find((o) => o.value === model.value)?.label ?? '')
const filtered = computed(() => props.options.filter((o) => normalize(o.label).includes(normalize(query.value))))

watch(query, () => (active.value = 0))
watch(active, async () => {
  await nextTick()
  list.value?.children[active.value]?.scrollIntoView({ block: 'nearest' })
})

function show() {
  if (open.value || props.disabled) return
  query.value = ''
  active.value = Math.max(0, props.options.findIndex((o) => o.value === model.value))
  open.value = true
}

function choose(option?: ComboboxOption) {
  if (option) model.value = option.value
  open.value = false
}

function move(step: number) {
  if (!open.value) return show()
  const n = filtered.value.length
  if (n) active.value = (active.value + step + n) % n
}

function onInput(event: Event) {
  open.value = true
  query.value = (event.target as HTMLInputElement).value
}

function onEnter(event: KeyboardEvent) {
  if (!open.value) return
  event.preventDefault()
  choose(filtered.value[active.value])
}
</script>

<template>
  <div class="relative">
    <label :for="id" class="mb-1.5 block text-sm font-medium text-ink" :class="{ 'sr-only': hideLabel }">{{ label }}</label>
    <input
      :id="id"
      role="combobox"
      autocomplete="off"
      aria-autocomplete="list"
      :aria-expanded="open"
      :aria-controls="`${id}-list`"
      :aria-activedescendant="open && filtered.length ? `${id}-option-${active}` : undefined"
      :disabled="disabled"
      :value="open ? query : selected"
      :placeholder="selected || 'Selecione'"
      class="min-h-12 w-full rounded-xl border border-field/60 bg-surface pr-9 pl-3 text-base text-ink placeholder:text-muted focus:outline-2 focus:outline-brand disabled:opacity-60"
      @click="show"
      @input="onInput"
      @blur="open = false"
      @keydown.down.prevent="move(1)"
      @keydown.up.prevent="move(-1)"
      @keydown.enter="onEnter"
      @keydown.esc="open = false"
    />
    <span aria-hidden="true" class="pointer-events-none absolute right-3 bottom-0 flex h-12 items-center text-muted">
      <svg viewBox="0 0 24 24" class="size-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6" /></svg>
    </span>
    <ul
      v-show="open"
      :id="`${id}-list`"
      ref="list"
      role="listbox"
      :aria-label="label"
      class="absolute z-20 mt-1 max-h-60 w-full overflow-auto rounded-xl border border-line bg-surface py-1 shadow-lg"
    >
      <li
        v-for="(option, i) in filtered"
        :id="`${id}-option-${i}`"
        :key="option.value"
        role="option"
        :aria-selected="option.value === model"
        class="cursor-pointer px-3 py-2.5 text-sm text-ink"
        :class="{ 'bg-canvas': i === active, 'font-semibold': option.value === model }"
        @mousedown.prevent="choose(option)"
        @mousemove="active = i"
      >
        {{ option.label }}
      </li>
      <li v-if="!filtered.length" class="px-3 py-2.5 text-sm text-muted">Nenhuma opção encontrada</li>
    </ul>
  </div>
</template>
