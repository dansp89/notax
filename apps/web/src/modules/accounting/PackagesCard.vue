<script setup lang="ts">
import { onMounted } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { download, type AccountingPackage } from '../../lib/api'
import { countNotes, formatDateTime, formatMoney } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'

const props = defineProps<{ periodId: string; canShare: boolean }>()
defineEmits<{ share: [item: AccountingPackage] }>()
const { items, cursor, state: list, reload, more } = usePagedList<AccountingPackage>(() => `/accounting/packages?periodId=${props.periodId}`)
const { state, run } = useAction()
onMounted(reload)
const save = (p: AccountingPackage) => run(() => download(`/accounting/packages/${p.id}/download`, `notax-${p.competence}-v${p.version}.zip`))
</script>

<template>
  <UiCard v-if="items.length || list.error" title="Pacotes gerados">
    <UiAlert v-if="state.error || list.error" tone="error" class="mb-4">{{ state.error || list.error }}</UiAlert>
    <ul class="-my-3 divide-y divide-line">
      <li v-for="p in items" :key="p.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
        <div class="min-w-0">
          <p class="font-medium">Versão {{ p.version }}</p>
          <p class="text-sm text-muted">{{ countNotes(p.summary.documentCount) }} · {{ formatMoney(p.summary.totalAmount) }}</p>
          <p class="text-sm text-muted">{{ p.createdByName ?? 'Usuário removido' }} · {{ formatDateTime(p.createdAt) }}</p>
        </div>
        <div class="flex gap-2">
          <UiButton v-if="canShare" variant="secondary" :aria-label="`Compartilhar versão ${p.version}`" @click="$emit('share', p)">Compartilhar</UiButton>
          <UiButton variant="secondary" :disabled="state.busy" :aria-label="`Baixar versão ${p.version}`" @click="save(p)">Baixar</UiButton>
        </div>
      </li>
    </ul>
    <UiButton v-if="cursor" variant="secondary" class="mt-4" :busy="list.busy" @click="more">Carregar mais</UiButton>
  </UiCard>
</template>
