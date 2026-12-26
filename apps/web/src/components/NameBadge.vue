<script setup lang="ts">
import { initials } from '../lib/avatar'

/** Iniciais decorativas: o nome sempre aparece ao lado. */
withDefaults(defineProps<{ name: string; square?: boolean }>(), { square: false })
</script>

<template>
  <span aria-hidden="true" class="grid size-11 shrink-0 place-items-center bg-brand/12 font-semibold text-brand select-none" :class="square ? 'rounded-xl' : 'rounded-full'">{{ initials(name) }}</span>
</template>
