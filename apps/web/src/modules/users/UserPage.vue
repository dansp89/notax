<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import NameBadge from '../../components/NameBadge.vue'
import StatusPill from '../../components/StatusPill.vue'
import TabBar from '../../components/TabBar.vue'
import { api, type PlatformUser, type PlatformUserDetail } from '../../lib/api'
import { formatDateTime, roleHints, roleOptions } from '../../lib/labels'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { userStatus } from './userStatus'

const props = defineProps<{ id: string }>()
const path = `/platform/users/${encodeURIComponent(props.id)}`
const user = ref<PlatformUserDetail>()
const tabs = [
  { id: 'cadastro', label: 'Cadastro' },
  { id: 'acessos', label: 'Workspaces' },
  { id: 'seguranca', label: 'Segurança' },
]
const tab = ref('cadastro')
const isDevelop = computed(() => user.value?.systemRole === 'develop')
const page = useAction()
const load = async () => {
  user.value = await api<PlatformUserDetail>('GET', path)
  form.name = user.value.name
  form.email = user.value.email
}
onMounted(() => page.run(load))
const merge = (next: PlatformUser) => (user.value = { ...user.value!, ...next })

const form = reactive({ name: '', email: '' })
const saved = ref(false)
const edit = useAction()
const save = () => {
  saved.value = false
  return edit.run(async () => {
    merge(await api<PlatformUser>('PATCH', path, { ...form }))
    form.name = user.value!.name
    form.email = user.value!.email
    saved.value = true
  })
}
const unchanged = computed(() => form.name.trim() === user.value?.name && form.email.trim().toLowerCase() === user.value?.email)

const access = useAction()
const add = reactive({ workspaceId: '', role: 'member' })
const removing = ref('')
const available = computed(() => session.workspaces.filter((w) => !user.value?.memberships.some((m) => m.workspaceId === w.id)).map((w) => ({ value: w.id, label: w.name })))
const members = (workspaceId: string) => `/workspaces/${workspaceId}/members`
const join = () =>
  access.run(async () => {
    await api('POST', members(add.workspaceId), { email: user.value!.email, role: add.role })
    add.workspaceId = ''
    await load()
  })
const changeRole = (m: PlatformUserDetail['memberships'][number], role: string) =>
  access.run(async () => {
    await api('PATCH', `${members(m.workspaceId)}/${m.id}`, { role })
    await load()
  })
const leave = (m: PlatformUserDetail['memberships'][number]) =>
  access.run(async () => {
    await api('DELETE', `${members(m.workspaceId)}/${m.id}`)
    removing.value = ''
    await load()
  })

const security = useAction()
const done = ref('')
const password = ref('')
const suspending = ref(false)
const act = (action: 'suspend' | 'reactivate' | 'access-link' | 'password', message: string) => {
  done.value = ''
  return security.run(async () => {
    merge(await api<PlatformUser>('POST', `${path}/${action}`, action === 'password' ? { password: password.value } : undefined))
    password.value = ''
    suspending.value = false
    done.value = message
  })
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="page.state.error" tone="error">{{ page.state.error }}</UiAlert>
    <template v-if="user">
      <header class="flex flex-wrap items-center gap-x-4 gap-y-3 px-1">
        <NameBadge :name="user.name" class="!size-14 text-xl" />
        <div class="min-w-0 flex-1 basis-48">
          <h1 class="text-xl font-bold break-words">{{ user.name }}</h1>
          <p class="text-sm break-all text-muted">{{ user.email }}</p>
        </div>
        <StatusPill v-if="isDevelop" tone="brand">Develop</StatusPill>
        <StatusPill v-else :tone="userStatus(user).tone">{{ userStatus(user).label }}</StatusPill>
      </header>

      <TabBar v-model="tab" :tabs="tabs" label="Usuário" />

      <div v-show="tab === 'cadastro'" id="painel-cadastro" role="tabpanel" aria-labelledby="aba-cadastro">
        <UiCard title="Dados da pessoa">
          <p v-if="isDevelop" class="text-sm text-muted">Esta é a conta que administra a instalação. <RouterLink :to="{ name: 'profile' }" class="font-medium text-brand underline">Alterar no meu perfil</RouterLink></p>
          <form v-else class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="save">
            <UiInput v-model="form.name" label="Nome" maxlength="120" autocomplete="off" :error="edit.state.fields.name" />
            <UiInput v-model="form.email" label="E-mail" type="email" autocomplete="off" :error="edit.state.fields.email" />
            <UiAlert v-if="edit.state.error" tone="error" class="sm:col-span-2">{{ edit.state.error }}</UiAlert>
            <UiAlert v-else-if="saved" tone="success" class="sm:col-span-2">Dados salvos.</UiAlert>
            <UiButton type="submit" class="justify-self-start" :busy="edit.state.busy" :disabled="unchanged">Salvar dados</UiButton>
          </form>
          <p class="mt-4 border-t border-line pt-4 text-sm text-muted">Conta criada em {{ formatDateTime(user.createdAt) }}.</p>
        </UiCard>
      </div>

      <div v-show="tab === 'acessos'" id="painel-acessos" role="tabpanel" aria-labelledby="aba-acessos" class="grid grid-cols-1 gap-5">
        <UiAlert v-if="access.state.error" tone="error">{{ access.state.error }}</UiAlert>
        <UiCard title="Workspaces que acessa">
          <p v-if="isDevelop" class="mb-4 text-sm text-muted">A conta develop acessa todos. Abaixo, só aqueles em que ela é membro.</p>
          <p v-if="!user.memberships.length" class="text-sm text-muted">Esta pessoa não participa de nenhum workspace.</p>
          <ul v-else class="-my-3 divide-y divide-line">
            <li v-for="m in user.memberships" :key="m.id" class="grid grid-cols-1 gap-3 py-3 sm:grid-cols-[minmax(0,1fr)_11rem_7rem] sm:items-center">
              <RouterLink :to="{ name: 'workspace', params: { id: m.workspaceId } }" class="font-medium break-words underline-offset-4 hover:underline">{{ m.workspaceName }}</RouterLink>
              <UiCombobox :model-value="m.role" :label="`Papel em ${m.workspaceName}`" hide-label :options="roleOptions" :disabled="access.state.busy" @update:model-value="changeRole(m, $event)" />
              <UiButton v-if="removing !== m.id" variant="danger" class="justify-self-start" :aria-label="`Remover de ${m.workspaceName}`" @click="removing = m.id">Remover</UiButton>
              <UiButton v-else variant="danger" class="justify-self-start" :busy="access.state.busy" @click="leave(m)">Confirmar</UiButton>
            </li>
          </ul>
        </UiCard>
        <UiCard v-if="available.length" title="Dar acesso a outro workspace">
          <form class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="join">
            <UiCombobox v-model="add.workspaceId" label="Workspace" :options="available" />
            <div>
              <UiCombobox v-model="add.role" label="Papel" :options="roleOptions" />
              <p class="mt-1.5 text-sm text-muted">{{ roleHints[add.role as keyof typeof roleHints] }}</p>
            </div>
            <UiButton type="submit" class="justify-self-start" :busy="access.state.busy" :disabled="!add.workspaceId">Dar acesso</UiButton>
          </form>
        </UiCard>
      </div>

      <div v-show="tab === 'seguranca'" id="painel-seguranca" role="tabpanel" aria-labelledby="aba-seguranca" class="grid grid-cols-1 gap-5">
        <UiAlert v-if="security.state.error" tone="error">{{ security.state.error }}</UiAlert>
        <UiAlert v-if="done" tone="success">{{ done }}</UiAlert>
        <UiCard v-if="isDevelop"><p class="text-sm text-muted">A senha desta conta é trocada em <RouterLink :to="{ name: 'profile', params: { tab: 'senha' } }" class="font-medium text-brand underline">Meu perfil</RouterLink>. Ela não pode ser suspensa.</p></UiCard>
        <template v-else>
          <UiCard v-if="!user.suspendedAt" title="Senha">
            <form class="grid gap-4" novalidate @submit.prevent="act('password', 'Senha definida. As sessões da pessoa foram encerradas.')">
              <UiInput v-model="password" label="Definir nova senha" type="text" autocomplete="off" hint="Use pelo menos 10 caracteres e informe à pessoa." :error="security.state.fields.password" />
              <div class="flex flex-wrap gap-2">
                <UiButton type="submit" :busy="security.state.busy" :disabled="!password">Definir senha</UiButton>
                <UiButton variant="secondary" :disabled="security.state.busy" @click="act('access-link', `Enviamos a ${user.email} um link para criar a senha.`)">Enviar link por e-mail</UiButton>
              </div>
            </form>
          </UiCard>
          <UiCard :title="user.suspendedAt ? 'Conta suspensa' : 'Suspender conta'">
            <p class="mb-4 text-sm text-muted">
              {{ user.suspendedAt ? `Suspensa em ${formatDateTime(user.suspendedAt)}. A pessoa não consegue entrar.` : 'Encerra as sessões na hora e impede a entrada. Os dados continuam guardados.' }}
            </p>
            <UiButton v-if="user.suspendedAt" :busy="security.state.busy" @click="act('reactivate', 'Conta reativada.')">Reativar conta</UiButton>
            <UiButton v-else-if="!suspending" variant="danger" @click="suspending = true">Suspender conta</UiButton>
            <UiButton v-else variant="danger" :busy="security.state.busy" @click="act('suspend', 'Conta suspensa.')">Confirmar suspensão</UiButton>
          </UiCard>
        </template>
      </div>
    </template>
  </div>
</template>
