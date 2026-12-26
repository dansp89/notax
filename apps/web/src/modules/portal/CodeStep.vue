<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { api, ApiError, type ShareCodeSent } from '../../lib/api'
import { useAction } from '../../lib/useAction'

defineProps<{ recipient: string }>()
const emit = defineEmits<{ verified: [] }>()
const code = ref('')
const asking = ref(false) // mostra o campo do código
const sent = ref<ShareCodeSent>()
const wait = ref(0)
const { state, run } = useAction()

let timer: ReturnType<typeof setInterval> | undefined
onBeforeUnmount(() => clearInterval(timer))
function countdown(seconds: number) {
  clearInterval(timer)
  wait.value = seconds
  timer = setInterval(() => {
    if (--wait.value <= 0) clearInterval(timer)
  }, 1000)
}

const send = () =>
  run(async () => {
    try {
      sent.value = await api<ShareCodeSent>('POST', '/public/share-otp')
      countdown(sent.value.resendAfterSeconds)
      code.value = ''
    } catch (e) {
      // Um código recente continua valendo: basta digitá-lo.
      if (e instanceof ApiError && e.code === 'CODE_RECENTLY_SENT') asking.value = true
      throw e
    }
    asking.value = true
  })
const verify = () =>
  run(async () => {
    await api('POST', '/public/share-otp/verify', { code: code.value })
    emit('verified')
  })
</script>

<template>
  <form class="mx-auto grid max-w-sm gap-4" novalidate @submit.prevent="asking ? verify() : send()">
    <h1 class="text-2xl font-bold">Confirme que é você</h1>
    <p class="text-muted">
      Para abrir o pacote contábil, informe um código de 6 dígitos. Ele chega ao
      <template v-if="recipient">e-mail <strong class="break-words text-ink">{{ recipient }}</strong>.</template>
      <template v-else>seu e-mail.</template>
    </p>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <template v-if="asking">
      <UiAlert v-if="sent && !state.error" tone="success">Código enviado. Ele vale por {{ sent.validForMinutes }} minutos.</UiAlert>
      <UiInput v-model="code" label="Código" inputmode="numeric" autocomplete="one-time-code" maxlength="7" :error="state.fields.code" />
      <UiButton type="submit" :busy="state.busy">Entrar</UiButton>
      <UiButton variant="secondary" :disabled="state.busy || wait > 0" @click="send">{{ wait > 0 ? `Enviar outro código em ${wait} s` : 'Enviar outro código' }}</UiButton>
    </template>
    <template v-else>
      <UiButton type="submit" :busy="state.busy">Enviar código</UiButton>
      <UiButton variant="secondary" @click="asking = true">Já tenho um código</UiButton>
    </template>
  </form>
</template>
