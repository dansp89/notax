<script setup lang="ts">
import { useId } from 'vue'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string; error?: string }>()
const model = defineModel<string>({ required: true })
const id = useId()
</script>

<template>
  <div>
    <label :for="id" class="mb-1.5 block text-sm font-medium text-ink">{{ label }}</label>
    <textarea
      :id="id"
      v-model="model"
      v-bind="$attrs"
      rows="3"
      :aria-invalid="!!error"
      :aria-describedby="error ? `${id}-note` : undefined"
      class="w-full rounded-xl border bg-surface px-3 py-2.5 text-base text-ink focus:outline-2 focus:outline-brand"
      :class="error ? 'border-danger' : 'border-field/60'"
    />
    <p v-if="error" :id="`${id}-note`" class="mt-1.5 text-sm text-danger">{{ error }}</p>
  </div>
</template>
