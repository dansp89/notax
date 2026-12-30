<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { useRouter } from 'vue-router'
import type { PlatformUser } from '../../lib/api'
import NewAccountForm from './NewAccountForm.vue'

const router = useRouter()
const created = ref<{ user: PlatformUser; message: string }>()
</script>

<template>
  <UiCard v-if="created" title="Usuário cadastrado">
    <UiAlert tone="success">{{ created.message }}</UiAlert>
    <div class="actions mt-4">
      <UiButton class="!whitespace-normal" @click="router.replace({ name: 'user', params: { id: created.user.id } })">Abrir {{ created.user.name }}</UiButton>
      <UiButton variant="secondary" @click="created = undefined">Cadastrar outro</UiButton>
    </div>
  </UiCard>
  <NewAccountForm v-else @created="(user, message) => (created = { user, message })" @cancel="router.push({ name: 'users' })" />
</template>
