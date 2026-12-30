<script setup lang="ts">
import { UiButton } from '@notax/ui'
import { keyboardOpen } from '../lib/keyboard'
import { discardAll, hasChanges, saveAll, saving } from '../lib/saving'
import AppIcon from './AppIcon.vue'

const key = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘ S' : 'Ctrl + S'
</script>

<template>
  <!-- A região existe sempre: leitores de tela anunciam o que muda dentro dela. -->
  <div role="status" class="pointer-events-none fixed inset-x-3 bottom-[calc(var(--dock)+6rem)] z-10 md:right-6 md:bottom-5 md:left-[calc(var(--menu)+1.5rem)]">
    <div
      v-if="!keyboardOpen && (hasChanges || saving.result === 'saved')"
      class="page-enter pointer-events-auto mx-auto flex max-w-2xl flex-wrap items-center justify-end gap-2 rounded-2xl border bg-surface p-2.5 pl-4 shadow-bar"
      :class="hasChanges && saving.result === 'failed' ? 'border-danger' : 'border-brand'"
    >
      <template v-if="hasChanges">
        <p class="min-w-0 flex-1 basis-24 text-sm leading-tight font-medium" :class="saving.result === 'failed' && 'text-danger'">
          {{ saving.result === 'failed' ? 'Nem tudo foi salvo. Confira o aviso na tela.' : 'Alterações não salvas' }}
        </p>
        <UiButton variant="secondary" class="!min-h-11 !px-4" :disabled="saving.busy" @click="discardAll">Descartar</UiButton>
        <UiButton class="!min-h-11 gap-2 !px-4" :busy="saving.busy" :title="key" @click="saveAll">
          Salvar<kbd class="hidden rounded-md bg-black/15 px-1.5 py-0.5 font-sans text-xs md:inline">{{ key }}</kbd>
        </UiButton>
      </template>
      <p v-else class="flex min-h-11 flex-1 items-center gap-2 text-sm font-medium"><AppIcon name="check" class="!size-5 text-brand" />Alterações salvas.</p>
    </div>
  </div>
</template>
