<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, ApiError, type SharedDocumentDetail } from '../../lib/api'
import { authorizationLabel, formatMoney, issuerLabel, pendingLabel } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import DocumentContent from '../documents/DocumentContent.vue'

const props = defineProps<{ id: string }>()
const router = useRouter()
const doc = ref<SharedDocumentDetail>()
const { state, run } = useAction()

/** Sem acesso válido, a página inicial do portal explica o que fazer. */
const guarded = (action: () => Promise<void>) =>
  run(async () => {
    try {
      await action()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) await router.replace({ name: 'portal' })
      throw e
    }
  })
onMounted(() =>
  guarded(async () => {
    doc.value = await api<SharedDocumentDetail>('GET', `/public/accounting-package/documents/${encodeURIComponent(props.id)}`)
  }),
)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <RouterLink :to="{ name: 'portal' }" class="justify-self-start py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Voltar para o pacote</RouterLink>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!doc && !state.error" kind="detail" :count="6" />
    <template v-if="doc">
      <header>
        <h1 class="text-2xl font-bold break-words">{{ issuerLabel(doc) }}</h1>
        <p class="mt-1 text-xl font-semibold tabular-nums">{{ doc.totalAmount ? formatMoney(doc.totalAmount) : 'Valor não informado' }}</p>
        <p v-if="doc.notes" class="mt-2 whitespace-pre-line text-muted">{{ doc.notes }}</p>
      </header>
      <UiAlert v-if="doc.pending.length">
        <p class="font-medium">Pendências</p>
        <ul class="mt-1 list-disc pl-5">
          <li v-for="p in doc.pending" :key="p">{{ pendingLabel(p) }}</li>
        </ul>
      </UiAlert>
      <UiAlert v-if="doc.fiscalStatus === 'cancelled'" tone="error">Nota cancelada pelo emitente, segundo a SEFAZ.</UiAlert>
      <UiAlert v-if="doc.fiscalStatus === 'authorized'">{{ authorizationLabel(doc) }}</UiAlert>
      <DocumentContent :document="doc" />
    </template>
  </div>
</template>
