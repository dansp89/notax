<script setup lang="ts">
import type { Selection } from '../lib/selection'
import IconButton from './IconButton.vue'

/** Barra acima de uma lista: liga a escolha de vários e mostra as ações, no slot. */
defineProps<{ selection: Selection; allLabel: string; summary: string; /** Dentro de um cartão, o ícone acompanha a coluna de ações. */ card?: boolean }>()
</script>

<template>
  <div class="flex min-h-11 items-center gap-1" :class="selection.on.value ? 'rounded-xl bg-brand/12 pl-3' : card ? '-mr-2' : 'mr-2 ml-1'">
    <template v-if="selection.on.value">
      <label class="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-3 text-sm font-medium">
        <input
          type="checkbox"
          class="size-5 shrink-0 accent-brand"
          :checked="selection.all.value"
          :indeterminate="!selection.all.value && selection.chosen.value.length > 0"
          @change="selection.toggleAll"
        />
        <span class="truncate" aria-live="polite">{{ selection.all.value || !selection.chosen.value.length ? allLabel : selection.chosen.value.length === 1 ? '1 item' : `${selection.chosen.value.length} itens` }}</span>
      </label>
      <slot :empty="!selection.all.value && !selection.chosen.value.length" />
      <IconButton icon="close" label="Cancelar seleção" @click="selection.stop" />
    </template>
    <template v-else>
      <p class="min-w-0 flex-1 truncate text-sm text-muted">{{ summary }}</p>
      <IconButton icon="select" label="Selecionar vários" @click="selection.start" />
    </template>
  </div>
</template>
