<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { useRouter } from 'vue-router'
import BootShimmer from './layouts/BootShimmer.vue'
import { onSaveKey } from './lib/saving'

const router = useRouter()
const failed = ref(false)
const ready = ref(false)
/** O endereço é aceito, mas o código da tela ainda está vindo. */
const moving = ref(false)
router.beforeEach(() => void (moving.value = true))
router.afterEach(() => {
  moving.value = false
  ready.value = true
})
router.onError(() => {
  moving.value = false
  failed.value = true
})
const reload = () => location.reload()
onMounted(() => window.addEventListener('keydown', onSaveKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onSaveKey))
</script>

<template>
  <main v-if="failed" class="mx-auto grid min-h-dvh max-w-sm content-center gap-4 p-6">
    <UiAlert tone="error">Não foi possível carregar o NotaX. Verifique sua conexão.</UiAlert>
    <UiButton @click="reload">Tentar novamente</UiButton>
  </main>
  <BootShimmer v-else-if="!ready" />
  <template v-else>
    <div v-if="moving" class="loading moving"><span class="shimmer h-full" /></div>
    <RouterView />
  </template>
</template>
