<script setup lang="ts">
import AppIcon from '../../components/AppIcon.vue'

/** Abre a própria nota no site da SEFAZ, em outra aba. */
defineProps<{ href: string }>()
</script>

<template>
  <a :href="href" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1.5 py-1 text-sm font-medium text-brand underline">
    Abrir esta nota na SEFAZ<AppIcon name="external" class="size-4!" />
  </a>
</template>
