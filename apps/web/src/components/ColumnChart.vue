<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import { shortMoney, ticks } from '../lib/metrics'

export interface Column {
  key: string
  label: string
  title: string
  value: number
  amount: string
  note: string
}
/** Colunas de uma única medida. Ponteiro, toque e setas do teclado mostram cada valor. */
const props = defineProps<{ columns: Column[]; label: string }>()
/** A coluna escolhida, por toque, clique ou teclado. */
const chosen = defineModel<string>({ required: true })

const HEIGHT = 240
const TOP = 26
const BOTTOM = 26
const plot = HEIGHT - TOP - BOTTOM

const id = useId()
const box = useTemplateRef('box')
const width = ref(0)
const observer = new ResizeObserver(([entry]) => (width.value = entry!.contentRect.width))
onMounted(() => observer.observe(box.value!))
onBeforeUnmount(() => observer.disconnect())

const marks = computed(() => ticks(Math.max(0, ...props.columns.map((c) => c.value))))
const top = computed(() => marks.value.at(-1) || 1)
const left = computed(() => Math.max(...marks.value.map((m) => shortMoney(m).length)) * 6.6 + 12)
const band = computed(() => Math.max(0, width.value - left.value) / Math.max(1, props.columns.length))
const y = (value: number) => TOP + plot * (1 - value / top.value)
const center = (i: number) => left.value + band.value * (i + 0.5)
const thickness = computed(() => Math.min(24, Math.max(1, Math.min(band.value - 2, band.value * 0.7))))

function shape(i: number) {
  const w = thickness.value
  const h = Math.max(2, HEIGHT - BOTTOM - y(props.columns[i]!.value)) // um valor pequeno ainda aparece
  const r = Math.min(4, w / 2, h)
  const x = center(i) - w / 2
  const base = HEIGHT - BOTTOM
  return `M${x} ${base}V${base - h + r}Q${x} ${base - h} ${x + r} ${base - h}H${x + w - r}Q${x + w} ${base - h} ${x + w} ${base - h + r}V${base}Z`
}
/** Nomes que não caberiam lado a lado são pulados, sempre no mesmo passo. */
const every = computed(() => Math.max(1, Math.ceil((Math.max(...props.columns.map((c) => c.label.length), 1) * 7 + 8) / Math.max(1, band.value))))

const pointed = ref<number | null>(null)
watch(() => props.columns, () => (pointed.value = null))
const picked = computed(() => props.columns.findIndex((c) => c.key === chosen.value))
const active = computed(() => pointed.value ?? (picked.value < 0 ? null : picked.value))
const highest = computed(() => {
  const best = props.columns.reduce((max, c, i) => (c.value > props.columns[max]!.value ? i : max), 0)
  return props.columns[best]?.value ? best : -1
})
const anchor = (x: number) => (x < left.value + 40 ? 'start' : x > width.value - 40 ? 'end' : 'middle')

function at(event: PointerEvent | MouseEvent) {
  const x = event.clientX - box.value!.getBoundingClientRect().left - left.value
  return Math.min(props.columns.length - 1, Math.max(0, Math.floor(x / band.value)))
}
function onMove(event: PointerEvent) {
  if (event.pointerType !== 'touch') pointed.value = at(event)
}
function onClick(event: MouseEvent) {
  const i = at(event)
  chosen.value = i === picked.value ? '' : props.columns[i]!.key
  if (!chosen.value) pointed.value = null
}
function onKey(event: KeyboardEvent) {
  const last = props.columns.length - 1
  const now = picked.value
  const next = { ArrowRight: Math.min(last, now + 1), ArrowLeft: now < 0 ? last : Math.max(0, now - 1), Home: 0, End: last, Escape: -1 }[event.key]
  if (next === undefined) return
  event.preventDefault()
  pointed.value = null
  chosen.value = props.columns[next]?.key ?? ''
}

const tip = computed(() => {
  const c = active.value === null ? undefined : props.columns[active.value]
  return c && { ...c, x: center(active.value!), y: y(c.value) }
})
const said = computed(() => {
  const c = props.columns[picked.value]
  return c ? `${c.title}: ${c.amount}, ${c.note}` : 'Use as setas para ler cada coluna'
})
</script>

<template>
  <div
    ref="box"
    role="slider"
    tabindex="0"
    :aria-label="label"
    aria-valuemin="0"
    :aria-valuemax="columns.length"
    :aria-valuenow="picked + 1"
    :aria-valuetext="said"
    class="relative touch-pan-y rounded-lg select-none focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-brand"
    :style="{ height: `${HEIGHT}px` }"
    @pointermove="onMove"
    @pointerleave="pointed = null"
    @click="onClick"
    @keydown="onKey"
  >
    <svg v-if="width" :width="width" :height="HEIGHT" class="absolute inset-0 overflow-visible" aria-hidden="true">
      <g v-for="m in marks" :key="m">
        <line :x1="left" :x2="width" :y1="y(m)" :y2="y(m)" class="stroke-line" shape-rendering="crispEdges" />
        <text :x="left - 8" :y="y(m)" dy="0.32em" text-anchor="end" class="fill-muted text-[11px] tabular-nums">{{ shortMoney(m) }}</text>
      </g>
      <rect v-if="active !== null" :x="left + band * active" :y="TOP" :width="band" :height="plot" class="fill-ink/6" rx="4" />
      <template v-for="(c, i) in columns" :key="c.key">
        <path v-if="c.value" :d="shape(i)" class="fill-chart transition-opacity" :class="{ 'opacity-45': active !== null && active !== i }" />
        <text v-if="i % every === 0" :x="center(i)" :y="HEIGHT - 8" text-anchor="middle" class="text-[11px]" :class="active === i ? 'fill-ink font-semibold' : 'fill-muted'">{{ c.label }}</text>
      </template>
      <text v-if="highest >= 0 && active === null" :x="center(highest)" :y="y(columns[highest]!.value) - 8" :text-anchor="anchor(center(highest))" class="fill-ink text-xs font-semibold">
        R$ {{ shortMoney(columns[highest]!.value) }}
      </text>
    </svg>
    <div
      v-if="tip"
      :id="`${id}-tip`"
      class="pointer-events-none absolute z-10 w-max max-w-52 rounded-xl border border-line bg-surface px-3 py-2 text-sm shadow-lg"
      :style="{
        left: `${tip.x}px`,
        top: `${Math.max(0, tip.y - 10)}px`,
        transform: `translate(${tip.x < 110 ? '-1rem' : tip.x > width - 110 ? 'calc(-100% + 1rem)' : '-50%'}, ${tip.y > 90 ? '-100%' : '0'})`,
      }"
    >
      <p class="font-semibold">{{ tip.amount }}</p>
      <p class="text-muted">{{ tip.title }}</p>
      <p class="text-muted">{{ tip.note }}</p>
    </div>
  </div>
</template>
