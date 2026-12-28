<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { download, type AccountingPackage } from '../../lib/api'
import { countNotes, formatCompetence, formatDateTime, formatMoney } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'

const props = defineProps<{ periodId?: string; canShare: boolean }>()
defineEmits<{ share: [item: AccountingPackage] }>()
const { items, cursor, state: list, reload, more } = usePagedList<AccountingPackage>(() => (props.periodId ? `/accounting/packages?periodId=${props.periodId}` : '/accounting/packages'))
const { state, run } = useAction()
onMounted(reload)
const formats = [
  { id: 'both', label: 'Ambos' },
  { id: 'notax', label: 'NotaX' },
  { id: 'sefaz', label: 'SEFAZ' },
] as const
const format = ref<(typeof formats)[number]['id']>('both')
const save = (p: AccountingPackage) =>
  run(() => download(`/accounting/packages/${p.id}/download?format=${format.value}`, format.value === 'both' ? p.fileName : p.fileName.replace(/\.zip$/, `_layout-${format.value}.zip`)))
</script>

<template>
  <LoadingShimmer v-if="!list.loaded && !list.error" />
  <UiAlert v-if="!periodId && list.loaded && !items.length && !list.error">
    Nenhum pacote ainda.
    <RouterLink :to="{ name: 'periods' }" class="font-medium text-brand underline">Fechar um mês</RouterLink>
  </UiAlert>
  <UiCard v-if="items.length || list.error" title="Pacotes gerados">
    <fieldset v-if="items.length" class="mb-5 border-b border-line pb-5">
      <legend class="mb-2 text-sm font-medium">Formato dos PDFs no ZIP</legend>
      <div class="grid grid-cols-3 gap-2 sm:max-w-md">
        <label
          v-for="f in formats"
          :key="f.id"
          class="flex min-h-11 cursor-pointer items-center justify-center rounded-xl border border-line px-3 text-sm font-semibold text-muted transition has-checked:border-brand has-checked:bg-brand/12 has-checked:text-brand has-focus-visible:outline-2 has-focus-visible:outline-brand"
        >
          <input v-model="format" type="radio" name="formato-zip" :value="f.id" class="sr-only" />{{ f.label }}
        </label>
      </div>
      <p class="mt-2 text-sm text-muted">Resumo e planilhas vão em todos. Pelo link, o contador recebe os dois formatos.</p>
    </fieldset>
    <UiAlert v-if="state.error || list.error" tone="error" class="mb-4">{{ state.error || list.error }}</UiAlert>
    <ul class="-my-3 divide-y divide-line">
      <li v-for="p in items" :key="p.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
        <div class="min-w-0">
          <p class="font-medium first-letter:uppercase"><template v-if="!periodId">{{ formatCompetence(p.competence) }} · </template>versão {{ p.version }}</p>
          <p class="text-sm text-muted">{{ countNotes(p.summary.documentCount) }} · {{ formatMoney(p.summary.totalAmount) }}</p>
          <p class="text-sm text-muted">{{ p.createdByName ?? 'Usuário removido' }} · {{ formatDateTime(p.createdAt) }}</p>
        </div>
        <div class="flex w-full flex-wrap gap-2 *:flex-1 *:whitespace-nowrap sm:w-auto sm:*:flex-none">
          <UiButton v-if="canShare" variant="secondary" :aria-label="`Compartilhar versão ${p.version}`" @click="$emit('share', p)">Compartilhar</UiButton>
          <UiButton :disabled="state.busy" :aria-label="`Baixar versão ${p.version}`" @click="save(p)">Baixar ZIP</UiButton>
        </div>
      </li>
    </ul>
    <UiButton v-if="cursor" variant="secondary" class="mt-4" :busy="list.busy" @click="more">Carregar mais</UiButton>
  </UiCard>
</template>
