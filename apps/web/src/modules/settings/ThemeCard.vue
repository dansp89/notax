<script setup lang="ts">
import { ref, watch } from 'vue'
import { UiCard, UiCombobox } from '@notax/ui'

const KEY = 'notax:theme'
const options = [
  { value: 'system', label: 'Igual ao sistema' },
  { value: 'light', label: 'Claro' },
  { value: 'dark', label: 'Escuro' },
]
const theme = ref(localStorage.getItem(KEY) ?? 'system')
watch(theme, (value) => {
  localStorage.setItem(KEY, value)
  const dark = value === 'dark' || (value === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
})
</script>

<template>
  <UiCard title="Aparência">
    <UiCombobox v-model="theme" label="Tema" :options="options" />
  </UiCard>
</template>
