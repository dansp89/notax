<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import IconButton from '../../components/IconButton.vue'
import NameBadge from '../../components/NameBadge.vue'
import StatusPill from '../../components/StatusPill.vue'
import TabBar from '../../components/TabBar.vue'
import { api, type PlatformUser, type PlatformUserDetail } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { formatDateTime, roleHints, roleOptions, systemRoleLabels } from '../../lib/labels'
import { session } from '../../lib/session'
import { saveAll, useSave } from '../../lib/saving'
import { once, one } from '../../lib/live'
import { useAction } from '../../lib/useAction'
import { useRoles } from './useRoles'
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
const isSuper = computed(() => user.value?.systemRole === 'super_admin')
const iAmDevelop = computed(() => session.user?.systemRole === 'develop')
/** A develop só muda no próprio perfil; um superadministrador, só pela develop. */
const locked = computed(() => isDevelop.value || (isSuper.value && !iAmDevelop.value))
const page = useAction()
const load = async () => void (user.value = await once(one<PlatformUserDetail>(path)))
function reset() {
  form.name = user.value?.name ?? ''
  form.email = user.value?.email ?? ''
}
onMounted(() =>
  page.run(async () => {
    await load()
    reset()
    superAdmin.value = isSuper.value
  }),
)
const merge = (next: PlatformUser) => (user.value = { ...user.value!, ...next })

const form = reactive({ name: '', email: '' })
const edit = useAction()
const save = () =>
  edit.run(async () => {
    merge(await api<PlatformUser>('PATCH', path, { ...form }))
    reset()
  })
const unchanged = computed(() => form.name.trim() === user.value?.name && form.email.trim().toLowerCase() === user.value?.email)
useSave({ dirty: () => !!user.value && !locked.value && !unchanged.value, save, discard: reset })

const platformAccess = useAction()
const superAdmin = ref(false)
useSave({
  dirty: () => !!user.value && iAmDevelop.value && !isDevelop.value && superAdmin.value !== isSuper.value,
  save: () =>
    platformAccess.run(async () => {
      merge(await api<PlatformUser>('PUT', `${path}/super-admin`, { enabled: superAdmin.value }))
    }),
  discard: () => (superAdmin.value = isSuper.value),
})

const access = useAction()
const add = reactive({ workspaceId: '', role: 'member' })
const available = computed(() => session.workspaces.filter((w) => !user.value?.memberships.some((m) => m.workspaceId === w.id)).map((w) => ({ value: w.id, label: w.name })))
const members = (workspaceId: string) => `/workspaces/${workspaceId}/members`
const join = () =>
  access.run(async () => {
    await api('POST', members(add.workspaceId), { email: user.value!.email, role: add.role })
    add.workspaceId = ''
    await load()
  })
const { roleOf, setRole } = useRoles(
  () => user.value?.memberships ?? [],
  access,
  (m, role) => api('PATCH', `${members(m.workspaceId)}/${m.id}`, { role }),
  load,
)
async function leave(m: PlatformUserDetail['memberships'][number]) {
  const question = { title: `Remover de ${m.workspaceName}?`, text: 'A pessoa perde o acesso só a este workspace. Os links que ela criou nele para o contador deixam de valer.', confirm: 'Remover', danger: true }
  if (await confirmAction(question, () => api('DELETE', `${members(m.workspaceId)}/${m.id}`))) await access.run(load)
}

const security = useAction()
const done = ref('')
const password = ref('')
const act = (action: 'suspend' | 'reactivate' | 'access-link' | 'password', message: string) => {
  done.value = ''
  return security.run(async () => {
    merge(await api<PlatformUser>('POST', `${path}/${action}`, action === 'password' ? { password: password.value } : undefined))
    password.value = ''
    done.value = message
  })
}
const suspend = async () => {
  const question = { title: `Suspender ${user.value!.name}?`, text: 'As sessões e os links que a pessoa criou para o contador terminam, e ela não consegue mais entrar. Os dados continuam guardados.', confirm: 'Suspender', danger: true }
  if (await confirmAction(question, async () => {})) await act('suspend', 'Conta suspensa.')
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="page.state.error" tone="error">{{ page.state.error }}</UiAlert>
    <LoadingShimmer v-if="!user && !page.state.error" kind="detail" />
    <template v-if="user">
      <header class="flex flex-wrap items-center gap-x-4 gap-y-3 px-1">
        <NameBadge :name="user.name" class="!size-14 text-xl" />
        <div class="min-w-0 flex-1 basis-48">
          <h1 class="text-xl font-bold break-words">{{ user.name }}</h1>
          <p class="truncate text-sm text-muted" :title="user.email">{{ user.email }}</p>
        </div>
        <StatusPill v-if="user.systemRole && !user.suspendedAt" tone="brand">{{ systemRoleLabels[user.systemRole] }}</StatusPill>
        <StatusPill v-else :tone="userStatus(user).tone">{{ userStatus(user).label }}</StatusPill>
      </header>

      <TabBar v-model="tab" :tabs="tabs" label="Usuário" />

      <div v-show="tab === 'cadastro'" id="painel-cadastro" role="tabpanel" aria-labelledby="aba-cadastro">
        <UiCard title="Dados da pessoa">
          <p v-if="isDevelop" class="text-sm text-muted">Esta é a conta que administra a instalação. <RouterLink :to="{ name: 'profile' }" class="font-medium text-brand underline">Alterar no meu perfil</RouterLink></p>
          <p v-else-if="locked" class="text-sm text-muted">Só a conta develop altera os dados de um superadministrador.</p>
          <form v-else class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="saveAll">
            <UiInput v-model="form.name" label="Nome" maxlength="120" autocomplete="off" :error="edit.state.fields.name" />
            <UiInput v-model="form.email" label="E-mail" type="email" autocomplete="off" :error="edit.state.fields.email" />
            <UiAlert v-if="edit.state.error" tone="error" class="sm:col-span-2">{{ edit.state.error }}</UiAlert>
            <button type="submit" class="hidden" tabindex="-1">Salvar</button>
          </form>
          <p class="mt-4 border-t border-line pt-4 text-sm text-muted">Conta criada em {{ formatDateTime(user.createdAt) }}.</p>
        </UiCard>
      </div>

      <div v-show="tab === 'acessos'" id="painel-acessos" role="tabpanel" aria-labelledby="aba-acessos" class="grid grid-cols-1 gap-5">
        <UiAlert v-if="access.state.error" tone="error">{{ access.state.error }}</UiAlert>
        <UiCard v-if="iAmDevelop && !isDevelop" title="Acesso à plataforma">
          <label class="flex min-h-11 cursor-pointer items-start gap-3">
            <input v-model="superAdmin" type="checkbox" class="mt-0.5 size-5 shrink-0 accent-brand" />
            <span>Superadministrador<span class="block text-sm text-muted">Acessa todos os workspaces, as contas e a instalação, como a develop. Só a develop concede ou retira.</span></span>
          </label>
          <UiAlert v-if="platformAccess.state.error" tone="error" class="mt-3">{{ platformAccess.state.error }}</UiAlert>
        </UiCard>
        <UiCard title="Workspaces que acessa">
          <p v-if="user.systemRole" class="mb-4 text-sm text-muted">Esta conta acessa todos. Abaixo, só aqueles em que ela é membro.</p>
          <p v-if="!user.memberships.length" class="text-sm text-muted">Esta pessoa não participa de nenhum workspace.</p>
          <ul v-else class="-my-3 divide-y divide-line">
            <li v-for="m in user.memberships" :key="m.id" class="grid grid-cols-[minmax(0,1fr)_2.75rem] items-center gap-3 py-3 sm:grid-cols-[minmax(0,1fr)_11rem_2.75rem]">
              <RouterLink :to="{ name: 'workspace', params: { id: m.workspaceId } }" class="font-medium break-words underline-offset-4 hover:underline">{{ m.workspaceName }}</RouterLink>
              <UiCombobox class="order-last col-span-2 sm:order-none sm:col-span-1" :model-value="roleOf(m)" :label="`Papel em ${m.workspaceName}`" hide-label :options="roleOptions" :disabled="access.state.busy" @update:model-value="setRole(m, $event)" />
              <IconButton icon="trash" :label="`Remover de ${m.workspaceName}`" tone="danger" :disabled="access.state.busy" @click="leave(m)" />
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
        <UiCard v-else-if="locked"><p class="text-sm text-muted">Só a conta develop altera ou suspende um superadministrador.</p></UiCard>
        <template v-else>
          <UiCard v-if="!user.suspendedAt" title="Senha">
            <form class="grid gap-4" novalidate @submit.prevent="act('password', 'Senha definida. As sessões da pessoa foram encerradas.')">
              <UiInput v-model="password" label="Definir nova senha" type="text" autocomplete="off" hint="Use pelo menos 10 caracteres e informe à pessoa. Ou envie a ela, por e-mail, um link para criar a senha." :error="security.state.fields.password" />
              <div class="flex gap-2 *:flex-1 *:px-2 *:whitespace-nowrap sm:*:flex-none sm:*:px-5">
                <UiButton type="submit" :busy="security.state.busy" :disabled="!password">Definir senha</UiButton>
                <UiButton variant="secondary" :disabled="security.state.busy" @click="act('access-link', `Enviamos a ${user.email} um link para criar a senha.`)">Enviar link</UiButton>
              </div>
            </form>
          </UiCard>
          <UiCard :title="user.suspendedAt ? 'Conta suspensa' : 'Suspender conta'">
            <p class="mb-4 text-sm text-muted">
              {{ user.suspendedAt ? `Suspensa em ${formatDateTime(user.suspendedAt)}. A pessoa não consegue entrar.` : 'Encerra as sessões e os links que a pessoa criou para o contador, e impede a entrada. Os dados continuam guardados.' }}
            </p>
            <UiButton v-if="user.suspendedAt" :busy="security.state.busy" @click="act('reactivate', 'Conta reativada.')">Reativar conta</UiButton>
            <UiButton v-else variant="danger" class="-ml-5" :busy="security.state.busy" @click="suspend">Suspender conta</UiButton>
          </UiCard>
        </template>
      </div>
    </template>
  </div>
</template>
