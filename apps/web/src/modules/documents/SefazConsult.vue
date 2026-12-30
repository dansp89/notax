<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type CaptureResult } from '../../lib/api'
import { useAction } from '../../lib/useAction'

/** Consulta a nota pela chave sem sair do NotaX: a pessoa só digita o código da imagem. */
const props = defineProps<{ accessKey: string }>()
const emit = defineEmits<{ saved: [result: CaptureResult]; close: [] }>()
const captcha = ref('')
const challenge = ref<{ sessionId: string; image: string }>()
const { state, run } = useAction()
const form = useTemplateRef('form')

async function load() {
  challenge.value = undefined
  captcha.value = ''
  challenge.value = await api<{ sessionId: string; image: string }>('POST', '/nfce/sefaz/consultations/challenge')
}
const start = () => run(load)
onMounted(async () => {
  await start()
  await nextTick()
  form.value?.scrollIntoView({ block: 'center', behavior: 'smooth' }) // no celular, ela abre abaixo da dobra
})

function submit() {
  const sessionId = challenge.value?.sessionId
  if (!sessionId || captcha.value.trim().length !== 4) return
  return run(async () => {
    let result: CaptureResult
    try {
      result = await api<CaptureResult>('POST', '/nfce/sefaz/consultations', { sessionId, accessKey: props.accessKey, captcha: captcha.value.trim() })
    } catch (e) {
      // Cada imagem vale para um envio: a próxima já aparece, junto com o motivo da recusa.
      await load().catch(() => {})
      throw e
    }
    emit('saved', result)
  })
}
</script>

<template>
  <form ref="form" class="grid grid-cols-1 gap-4 rounded-xl border border-line bg-surface p-4 text-ink" novalidate @submit.prevent="submit">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <template v-if="challenge">
      <p class="text-sm text-muted">Digite os quatro caracteres da imagem. A nota é salva com os itens e os valores.</p>
      <img :src="challenge.image" alt="Imagem da SEFAZ com o código" class="max-h-24 w-fit rounded border border-line" />
      <UiInput v-model="captcha" label="Código da imagem" autocomplete="off" autocapitalize="characters" maxlength="4" spellcheck="false" :error="state.fields.captcha" />
    </template>
    <LoadingShimmer v-else-if="state.busy" kind="lines" :count="2" label="Buscando a imagem da SEFAZ" />
    <div class="flex flex-wrap gap-2 *:grow sm:*:grow-0">
      <UiButton v-if="challenge" type="submit" :busy="state.busy" :disabled="captcha.trim().length !== 4">Buscar e salvar</UiButton>
      <UiButton type="button" variant="secondary" :busy="state.busy" @click="start">{{ challenge ? 'Trocar imagem' : 'Tentar de novo' }}</UiButton>
      <UiButton type="button" variant="secondary" @click="emit('close')">Cancelar</UiButton>
    </div>
  </form>
</template>
