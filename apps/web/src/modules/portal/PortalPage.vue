<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { UiAlert } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, ApiError, type SharedPackage, type ShareOpened } from '../../lib/api'
import { linkToken } from '../auth/linkToken'
import CodeStep from './CodeStep.vue'
import PackageView from './PackageView.vue'

const step = ref<'loading' | 'code' | 'package' | 'closed'>('loading')
const recipient = ref('')
const shared = ref<SharedPackage>()
const message = ref('')
const left = ref(false)

async function load() {
  try {
    if (linkToken.value) {
      const opened = await api<ShareOpened>('POST', '/public/share-sessions', { token: linkToken.value })
      linkToken.value = '' // já trocado por uma sessão
      recipient.value = opened.recipient
    }
    shared.value = await api<SharedPackage>('GET', '/public/accounting-package')
    step.value = 'package'
  } catch (e) {
    if (!(e instanceof ApiError)) throw e
    step.value = e.code === 'SHARE_CODE_REQUIRED' ? 'code' : 'closed'
    message.value = e.message
    left.value = false
  }
}
onMounted(load)
// Colar o link na mesma aba muda só o fragmento, sem recriar a página.
watch(linkToken, (token) => token && load())

function leave() {
  left.value = true
  message.value = 'Você saiu. Para entrar de novo, abra o link recebido.'
  step.value = 'closed'
}
</script>

<template>
  <CodeStep v-if="step === 'code'" :recipient="recipient" @verified="load" />
  <PackageView v-else-if="step === 'package' && shared" :shared="shared" @left="leave" />
  <UiAlert v-else-if="step === 'closed'" :tone="left ? 'success' : 'warning'">{{ message }}</UiAlert>
  <LoadingShimmer v-else kind="detail" label="Abrindo" />
</template>
