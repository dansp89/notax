<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import PhotoPicker from '../../components/PhotoPicker.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { api, type User } from '../../lib/api'
import { session, setUser } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const upload = async (image: Blob) => setUser(await api<User>('PUT', '/auth/me/avatar', image))
const remove = async () => {
  await api('DELETE', '/auth/me/avatar')
  await setUser({ ...session.user!, avatarId: null })
}

const name = ref(session.user?.name ?? '')
const saved = ref(false)
const form = useAction()
const save = () => {
  saved.value = false
  return form.run(async () => {
    await setUser(await api<User>('PATCH', '/auth/me', { name: name.value }))
    name.value = session.user!.name
    saved.value = true
  })
}
</script>

<template>
  <UiCard title="Foto e nome">
    <PhotoPicker class="mb-5" label="Foto do perfil" noun="foto" fit="cover" :present="!!session.user?.avatarId" :upload="upload" :remove="remove">
      <UserAvatar class="!size-24 text-3xl" />
    </PhotoPicker>
    <form class="grid gap-4" novalidate @submit.prevent="save">
      <UiAlert v-if="form.state.error" tone="error">{{ form.state.error }}</UiAlert>
      <UiAlert v-if="saved" tone="success">Nome salvo.</UiAlert>
      <UiInput v-model="name" label="Nome" autocomplete="name" maxlength="120" :error="form.state.fields.name" />
      <UiButton type="submit" class="justify-self-start" :busy="form.state.busy" :disabled="name.trim() === session.user?.name">Salvar nome</UiButton>
    </form>
  </UiCard>
</template>
