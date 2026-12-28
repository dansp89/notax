<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiCard, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type PlatformSetting } from '../../lib/api'
import { saveAll, useSave } from '../../lib/saving'
import { once, one } from '../../lib/live'
import { useAction } from '../../lib/useAction'
import { hints, labels } from './settings'

const props = defineProps<{ title: string; keys: readonly string[] }>()

const items = ref<PlatformSetting[]>([])
const form = reactive<Record<string, string | boolean>>({})
const { state, run } = useAction()

function show(list: PlatformSetting[]) {
  items.value = list.filter((s) => props.keys.includes(s.key)).sort((a, b) => props.keys.indexOf(a.key) - props.keys.indexOf(b.key))
  for (const s of items.value) form[s.key] = typeof s.value === 'boolean' ? s.value : String(s.value)
}
onMounted(() => run(async () => show((await once(one<{ items: PlatformSetting[] }>('/platform/settings'))).items)))

const numbers = computed(() => items.value.filter((s) => s.min !== null))
const switches = computed(() => items.value.filter((s) => s.min === null))
/** Um texto que não é número segue como nulo, e a API aponta o campo. */
const parse = (v: string | boolean) => (typeof v === 'boolean' ? v : /^\d+$/.test(v.trim()) ? Number(v) : null)

const changes = () => items.value.map((s) => [s.key, parse(form[s.key]!)] as const).filter(([key, v]) => v !== items.value.find((s) => s.key === key)!.value)
const save = () =>
  run(async () => {
    show((await api<{ items: PlatformSetting[] }>('PATCH', '/platform/settings', { values: Object.fromEntries(changes()) })).items)
  })
useSave({ dirty: () => changes().length > 0, save, discard: () => show(items.value) })
</script>

<template>
  <UiCard :title="title">
    <LoadingShimmer v-if="!items.length && !state.error" kind="form" />
    <form class="grid gap-4" novalidate @submit.prevent="saveAll">
      <label v-for="s in switches" :key="s.key" class="flex min-h-11 cursor-pointer items-center gap-3">
        <input v-model="form[s.key]" type="checkbox" class="size-5 shrink-0 accent-brand" />
        <span>
          {{ labels[s.key] ?? s.key }}
          <span v-if="hints[s.key]" class="block text-sm text-muted">{{ hints[s.key] }}</span>
        </span>
      </label>
      <div v-if="numbers.length" class="grid items-end gap-4 sm:grid-cols-2">
        <UiInput
          v-for="s in numbers"
          :key="s.key"
          :model-value="String(form[s.key])"
          :label="labels[s.key] ?? s.key"
          inputmode="numeric"
          autocomplete="off"
          :error="state.fields[s.key]"
          @update:model-value="form[s.key] = $event"
        />
      </div>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <button type="submit" class="hidden" tabindex="-1">Salvar</button>
    </form>
  </UiCard>
</template>
