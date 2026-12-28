<script setup lang="ts">
/** O contorno do que está para chegar. Só aparece se a espera durar mais que um instante. */
withDefaults(defineProps<{ kind?: 'rows' | 'lines' | 'card' | 'form' | 'detail' | 'sheet'; count?: number; label?: string }>(), { kind: 'card', count: 4, label: 'Carregando' })
</script>

<template>
  <div role="status" :aria-label="label" class="loading grid grid-cols-1 gap-4">
    <div v-if="kind === 'detail'" class="grid gap-3 px-1">
      <span class="shimmer h-7 w-3/5" />
      <span class="shimmer h-4 w-2/5" />
    </div>
    <div v-if="kind === 'rows' || kind === 'detail'" class="divide-y divide-line overflow-hidden rounded-2xl bg-surface shadow-card">
      <div v-for="n in count" :key="n" class="flex min-h-16 items-center justify-between gap-4 px-4 py-3">
        <span class="grid flex-1 gap-2">
          <span class="shimmer h-4" :class="n % 2 ? 'w-3/5' : 'w-2/5'" />
          <span class="shimmer h-3" :class="n % 2 ? 'w-2/5' : 'w-1/2'" />
        </span>
        <span class="shimmer h-4 w-20" />
      </div>
    </div>
    <div v-else-if="kind === 'lines'" class="grid gap-4 py-1">
      <div v-for="n in count" :key="n" class="grid gap-2">
        <span class="shimmer h-4" :class="n % 2 ? 'w-3/5' : 'w-2/5'" />
        <span class="shimmer h-3 w-1/3" />
      </div>
    </div>
    <div v-else-if="kind === 'form'" class="grid gap-5 sm:grid-cols-2">
      <div v-for="n in count" :key="n" class="grid gap-2">
        <span class="shimmer h-3.5 w-1/3" />
        <span class="shimmer h-12 !rounded-xl" />
      </div>
    </div>
    <span v-else-if="kind === 'sheet'" class="shimmer h-[calc(100dvh-14rem)] min-h-[32rem] !rounded-xl" />
    <div v-else class="grid gap-3 rounded-2xl bg-surface p-5 shadow-card">
      <span class="shimmer h-4 w-1/3" />
      <slot><span class="shimmer h-8 w-1/2" /><span class="shimmer h-4 w-2/5" /></slot>
    </div>
  </div>
</template>
