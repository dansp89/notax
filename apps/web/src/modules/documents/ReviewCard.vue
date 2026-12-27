<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput, UiTextarea } from '@notax/ui'
import { api, type DocumentDetail } from '../../lib/api'
import { formatDecimal, parseMoney } from '../../lib/labels'
import { workspace } from '../../lib/session'
import { saveAll, useSave } from '../../lib/saving'
import { useAction } from '../../lib/useAction'

type Field = 'issueDate' | 'totalAmount' | 'issuerName'
const props = defineProps<{ document: DocumentDetail }>()
const emit = defineEmits<{ updated: [document: DocumentDetail] }>()

const form = reactive({ issueDate: '', totalAmount: '', issuerName: '', notes: '' })
const { state, run } = useAction()
const canEdit = computed(() => workspace.value?.role !== 'viewer')
const reviewed = computed(() => props.document.processingStatus === 'reviewed')
/** Só o que a nota não informou pode ser preenchido. */
const editable = (field: Field) => props.document.dataSource !== 'xml' && (props.document[field] === null || props.document.manualFields.includes(field))
const anyEditable = computed(() => editable('issueDate') || editable('totalAmount') || editable('issuerName'))

const original = ref('')
function reset() {
  const d = props.document
  form.issueDate = d.issueDate ?? ''
  form.totalAmount = d.totalAmount ? formatDecimal(d.totalAmount, 2) : ''
  form.issuerName = d.issuerName ?? ''
  form.notes = d.notes ?? ''
  original.value = JSON.stringify(form)
}
watch(() => props.document, reset, { immediate: true })

function save(review?: boolean) {
  const body: Record<string, unknown> = { version: props.document.version, notes: form.notes }
  if (editable('issueDate')) body.issueDate = form.issueDate
  if (editable('issuerName')) body.issuerName = form.issuerName
  // Um valor ilegível segue como digitado: a API devolve o erro no campo.
  if (editable('totalAmount')) body.totalAmount = form.totalAmount.trim() && (parseMoney(form.totalAmount) ?? form.totalAmount)
  if (review !== undefined) body.reviewed = review
  return run(async () => {
    emit('updated', await api<DocumentDetail>('PATCH', `/nfce/documents/${props.document.id}`, body))
  })
}
useSave({ dirty: () => canEdit.value && JSON.stringify(form) !== original.value, save: () => save(), discard: reset })
</script>

<template>
  <UiCard title="Revisão">
    <p v-if="!canEdit" class="text-sm whitespace-pre-line text-muted">{{ document.notes || 'Sem observações.' }}</p>
    <form v-else class="grid grid-cols-1 gap-4" novalidate @submit.prevent="saveAll">
      <p v-if="anyEditable" class="text-sm text-muted">Preencha o que a nota não informou. Esses dados ficam marcados como manuais e são substituídos quando chegam os da SEFAZ.</p>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiInput v-if="editable('issuerName')" v-model="form.issuerName" label="Emitente" maxlength="120" autocomplete="off" :error="state.fields.issuerName" />
      <div v-if="editable('issueDate') || editable('totalAmount')" class="grid gap-4 sm:grid-cols-2">
        <UiInput v-if="editable('issueDate')" v-model="form.issueDate" label="Data de emissão" type="date" :error="state.fields.issueDate" />
        <UiInput v-if="editable('totalAmount')" v-model="form.totalAmount" label="Valor total (R$)" inputmode="decimal" placeholder="0,00" autocomplete="off" :error="state.fields.totalAmount" />
      </div>
      <UiTextarea v-model="form.notes" label="Observações" maxlength="1000" :error="state.fields.notes" />
      <div class="flex flex-wrap gap-3">
        <UiButton v-if="!reviewed" :busy="state.busy" @click="save(true)">Salvar e marcar como revisada</UiButton>
        <button type="submit" class="hidden" tabindex="-1">Salvar</button>
        <UiButton v-if="reviewed" variant="secondary" :busy="state.busy" @click="save(false)">Desfazer revisão</UiButton>
      </div>
    </form>
  </UiCard>
</template>
