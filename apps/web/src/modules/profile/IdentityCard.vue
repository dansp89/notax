<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiCard, UiInput } from '@notax/ui'
import PhotoPicker from '../../components/PhotoPicker.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { api, type User } from '../../lib/api'
import { session, setUser } from '../../lib/session'
import { saveAll, useSave } from '../../lib/saving'
import { useAction } from '../../lib/useAction'

const upload = async (image: Blob) => setUser(await api<User>('PUT', '/auth/me/avatar', image))
const remove = async () => {
  await api('DELETE', '/auth/me/avatar')
  await setUser({ ...session.user!, avatarId: null })
}

const gravatar = {
  label: 'Usar Gravatar',
  hint: 'Opcional. Copia a foto que você tem no Gravatar, que recebe só um código gerado do seu e-mail.',
  use: async () => setUser(await api<User>('POST', '/auth/me/avatar/gravatar')),
}

const name = ref(session.user?.name ?? '')
const form = useAction()
const save = () =>
  form.run(async () => {
    await setUser(await api<User>('PATCH', '/auth/me', { name: name.value }))
    name.value = session.user!.name
  })
useSave({ dirty: () => !!session.user && name.value.trim() !== session.user.name, save, discard: () => (name.value = session.user?.name ?? '') })
</script>

<template>
  <UiCard title="Foto e nome">
    <PhotoPicker class="mb-5" label="Foto do perfil" noun="foto" fit="cover" :present="!!session.user?.avatarId" :upload="upload" :remove="remove" :other="gravatar">
      <UserAvatar class="!size-24 text-3xl" />
    </PhotoPicker>
    <form class="grid gap-4" novalidate @submit.prevent="saveAll">
      <UiAlert v-if="form.state.error" tone="error">{{ form.state.error }}</UiAlert>
      <UiInput v-model="name" label="Nome" autocomplete="name" maxlength="120" :error="form.state.fields.name" />
      <button type="submit" class="hidden" tabindex="-1">Salvar</button>
    </form>
  </UiCard>
</template>
