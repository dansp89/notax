<script setup lang="ts">
import { useId } from 'vue'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string; error?: string; hint?: string }>()
const model = defineModel<string>({ required: true })
const id = useId()
</script>

<template>
  <div>
    <label :for="id" class="mb-1.5 block text-sm font-medium text-ink">{{ label }}</label>
    <input
      :id="id"
      v-model="model"
      v-bind="$attrs"
      :aria-invalid="!!error"
      :aria-describedby="error || hint ? `${id}-note` : undefined"
      class="min-h-12 w-full rounded-xl border bg-surface px-3 text-base text-ink placeholder:text-muted focus:outline-2 focus:outline-brand"
      :class="error ? 'border-danger' : 'border-field/60'"
    />
    <p v-if="error || hint" :id="`${id}-note`" class="mt-1.5 text-sm" :class="error ? 'text-danger' : 'text-muted'">
      {{ error || hint }}
    </p>
  </div>
</template>
