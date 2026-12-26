<script setup lang="ts">
import { computed, reactive } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import { api, type PlatformUser } from '../../lib/api'
import { roleHints, roleOptions } from '../../lib/labels'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const emit = defineEmits<{ created: [user: PlatformUser, message: string]; cancel: [] }>()
const OWN = 'own'
const form = reactive({ name: '', email: '', access: 'link', password: '', workspace: session.workspaceId || OWN, role: 'member' })
const accessOptions = [
  { value: 'link', label: 'Enviar link por e-mail' },
  { value: 'password', label: 'Definir a senha agora' },
]
const workspaces = computed(() => [...session.workspaces.map((w) => ({ value: w.id, label: w.name })), { value: OWN, label: 'Criar um só para a pessoa' }])
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    if (form.access === 'password' && !form.password) {
      state.fields = { password: 'Informe a senha.' }
      return
    }
    const shared = form.workspace !== OWN
    const u = await api<PlatformUser>('POST', '/platform/users', {
      name: form.name,
      email: form.email,
      password: form.access === 'password' ? form.password : '',
      workspaceId: shared ? form.workspace : '',
      role: shared ? form.role : '',
    })
    emit(
      'created',
      u,
      form.access === 'password' ? `Conta de ${u.name} criada. Informe a senha a ela; dá para trocá-la em Perfil.` : `Conta de ${u.name} criada. Enviamos a ${u.email} o link para criar a senha.`,
    )
  })
</script>

<template>
  <form class="grid grid-cols-1 gap-5" novalidate @submit.prevent="submit">
    <UiCard title="Quem é">
      <div class="grid items-start gap-4 sm:grid-cols-2">
        <UiInput v-model="form.name" label="Nome da pessoa" autocomplete="off" maxlength="120" :error="state.fields.name" />
        <UiInput v-model="form.email" label="E-mail da pessoa" type="email" autocomplete="off" :error="state.fields.email" />
      </div>
    </UiCard>
    <UiCard title="Como entra">
      <div class="grid items-start gap-4 sm:grid-cols-2">
        <UiCombobox v-model="form.access" label="Primeiro acesso" :options="accessOptions" />
        <UiInput v-if="form.access === 'password'" v-model="form.password" label="Senha inicial" type="text" autocomplete="off" hint="Use pelo menos 10 caracteres." :error="state.fields.password" />
        <p v-else class="text-sm text-muted sm:pt-9">A pessoa cria a própria senha pelo link.</p>
      </div>
    </UiCard>
    <UiCard title="O que acessa">
      <div class="grid items-start gap-4 sm:grid-cols-2">
        <div>
          <UiCombobox v-model="form.workspace" label="Workspace" :options="workspaces" />
          <p v-if="state.fields.workspaceId" class="mt-1.5 text-sm text-danger">{{ state.fields.workspaceId }}</p>
        </div>
        <div v-if="form.workspace !== OWN">
          <UiCombobox v-model="form.role" label="Papel" :options="roleOptions" />
          <p class="mt-1.5 text-sm text-muted">{{ roleHints[form.role as keyof typeof roleHints] }}</p>
        </div>
      </div>
    </UiCard>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <div class="flex flex-wrap gap-2">
      <UiButton type="submit" :busy="state.busy">Cadastrar</UiButton>
      <UiButton variant="secondary" :disabled="state.busy" @click="emit('cancel')">Cancelar</UiButton>
    </div>
  </form>
</template>
