<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { useRouter } from 'vue-router'
import { onSaveKey } from './lib/saving'

const router = useRouter()
const failed = ref(false)
router.onError(() => (failed.value = true))
const reload = () => location.reload()
onMounted(() => window.addEventListener('keydown', onSaveKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onSaveKey))
</script>

<template>
  <main v-if="failed" class="mx-auto grid min-h-dvh max-w-sm content-center gap-4 p-6">
    <UiAlert tone="error">Não foi possível carregar o NotaX. Verifique sua conexão.</UiAlert>
    <UiButton @click="reload">Tentar novamente</UiButton>
  </main>
  <RouterView v-else />
</template>
