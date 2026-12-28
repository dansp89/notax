<script setup lang="ts">
import { computed, ref } from 'vue'

export interface Bar {
  key: string
  title: string
  value: number
  amount: string
  note: string
  /** Com valor, a linha filtra a página por ele. */
  pick?: string
}
const props = withDefaults(defineProps<{ bars: Bar[]; first?: number; hint?: string }>(), { first: 6, hint: '' })
const emit = defineEmits<{ pick: [value: string] }>()
const open = ref(false)
const shown = computed(() => (open.value ? props.bars : props.bars.slice(0, props.first)))
const top = computed(() => Math.max(0, ...props.bars.map((b) => b.value)) || 1)
</script>

<template>
  <ul class="-mx-2 grid grid-cols-1">
    <li v-for="b in shown" :key="b.key">
      <component
        :is="b.pick ? 'button' : 'div'"
        :type="b.pick ? 'button' : undefined"
        :title="b.pick ? hint : undefined"
        class="block w-full rounded-xl px-2 py-2.5 text-left"
        :class="b.pick && 'cursor-pointer transition active:scale-[.99] hover:bg-line/40 focus-visible:outline-2 focus-visible:outline-brand'"
        @click="b.pick && emit('pick', b.pick)"
      >
        <span class="flex items-baseline justify-between gap-4">
          <span class="min-w-0 truncate font-medium">{{ b.title }}</span>
          <span class="shrink-0 font-semibold tabular-nums">{{ b.amount }}</span>
        </span>
        <span class="mt-1.5 block h-2 rounded-r bg-chart" :style="{ width: b.value ? `max(2px, ${(b.value / top) * 100}%)` : '0' }" />
        <span class="mt-1 block text-sm text-muted">{{ b.note }}</span>
      </component>
    </li>
  </ul>
  <button v-if="bars.length > first" type="button" class="mt-2 min-h-11 cursor-pointer rounded-lg font-medium text-brand underline focus-visible:outline-2 focus-visible:outline-brand" @click="open = !open">
    {{ open ? 'Mostrar menos' : `Mostrar mais ${bars.length - first}` }}
  </button>
</template>
