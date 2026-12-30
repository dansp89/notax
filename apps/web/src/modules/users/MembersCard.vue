<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import SelectBar from '../../components/SelectBar.vue'
import { api, ApiError, type Invite, type Member } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { countPeople, formatDateTime, roleHints, roleLabels, roleOptions } from '../../lib/labels'
import { all, live } from '../../lib/live'
import { onShown } from '../../lib/onShown'
import { confirmEach, useSelection } from '../../lib/selection'
import { loadWorkspaces, session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { useRoles } from './useRoles'

const props = defineProps<{ workspaceId: string }>()
const base = `/workspaces/${props.workspaceId}`
const role = computed(() => session.workspaces.find((w) => w.id === props.workspaceId)?.role)
const adding = ref(false)
const members = ref<Member[]>([])
const invites = ref<Invite[]>([])
const form = reactive({ email: '', role: 'member' })
const done = ref('')
const list = useAction()
const add = useAction()

/** Só o proprietário define quem acessa. A develop e os superadministradores agem como um. */
const canManage = computed(() => role.value === 'owner')
const isMe = (m: Member) => m.userId === session.user?.id

let timer: ReturnType<typeof setTimeout> | undefined
const stop = () => clearTimeout(timer)
onBeforeUnmount(stop)
onDeactivated(stop)
/** O envio leva um instante: confere algumas vezes até o convite ter validade. */
const load = async (tries = 5) => {
  stop()
  const showInvites = (list: Invite[]) => {
    invites.value = list
    stop()
    if (tries && list.some((i) => !i.expiresAt)) timer = setTimeout(() => void load(tries - 1).catch(() => {}), 2000)
  }
  if (!canManage.value) invites.value = []
  await Promise.all([live(all<Member>(`${base}/members`), (list) => void (members.value = list)), canManage.value && live(all<Invite>(`${base}/invites`), showInvites)])
}
onShown(() => list.run(() => load()))

/** A API diz quando a pessoa pode entrar na hora; nos demais casos, ela recebe um convite. */
async function addOrInvite(body: { email: string; role: string }) {
  try {
    const m = await api<Member>('POST', `${base}/members`, body)
    return `${m.name} já pode acessar este workspace.`
  } catch (e) {
    if (!(e instanceof ApiError) || !['INVITE_REQUIRED', 'USER_NOT_AVAILABLE'].includes(e.code)) throw e
    const i = await api<Invite>('POST', `${base}/invites`, body)
    return `Convite enviado para ${i.email}. A pessoa entra neste workspace depois de aceitar pelo link.`
  }
}
const submit = () => {
  done.value = ''
  return add.run(async () => {
    done.value = await addOrInvite({ ...form })
    form.email = ''
    adding.value = false
    await load()
  })
}
const resend = (i: Invite) =>
  list.run(async () => {
    done.value = await addOrInvite({ email: i.email, role: i.role })
    await load()
  })
const inviteSelection = useSelection(() => invites.value.map((i) => i.id))
async function cancel(ids: string[]) {
  const question = { title: ids.length === 1 ? 'Cancelar este convite?' : `Cancelar ${ids.length} convites?`, text: 'O link enviado por e-mail deixa de funcionar.', confirm: 'Cancelar convite', cancel: 'Voltar', danger: true }
  if (await confirmEach(question, ids, (id) => api('DELETE', `${base}/invites/${id}`))) inviteSelection.stop()
  await list.run(() => load())
}
const inviteStatus = (i: Invite) => (!i.expiresAt ? 'Aguardando o envio do e-mail' : new Date(i.expiresAt) < new Date() ? 'Expirou. Envie de novo.' : `Vale até ${formatDateTime(i.expiresAt)}`)

// O próprio papel muda por último: sem ele, as outras trocas seriam recusadas.
const { roleOf, setRole } = useRoles(
  () => [...members.value].sort((a, b) => Number(isMe(a)) - Number(isMe(b))),
  list,
  async (m, role) => {
    await api('PATCH', `${base}/members/${m.id}`, { role })
    if (isMe(m)) await loadWorkspaces()
  },
  load,
)
const search = ref('')
const normalize = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const shown = computed(() => members.value.filter((m) => normalize(`${m.name} ${m.email} ${roleLabels[m.role]}`).includes(normalize(search.value.trim()))))
const selection = useSelection(() => shown.value.filter((m) => !isMe(m)).map((m) => m.id))
const LOSES = 'só a este workspace. As contas continuam nos outros. Os links criados aqui para o contador deixam de valer.'
async function removeMany() {
  const ids = selection.chosen.value
  if (await confirmEach({ title: `Remover ${countPeople(ids.length)}?`, text: `Perdem o acesso ${LOSES}`, confirm: 'Remover', danger: true }, ids, (id) => api('DELETE', `${base}/members/${id}`))) selection.stop()
  await list.run(() => load())
}
async function remove(m: Member) {
  const me = isMe(m)
  const question = me
    ? { title: 'Sair deste workspace?', text: 'Você deixa de ver as notas dele, e os links que você criou para o contador deixam de valer.', confirm: 'Sair', danger: true }
    : { title: `Remover ${m.name}?`, text: 'A pessoa perde o acesso só a este workspace. A conta dela não é apagada e continua nos outros. Os links que ela criou aqui para o contador deixam de valer.', confirm: 'Remover', danger: true }
  if (!(await confirmAction(question, () => api('DELETE', `${base}/members/${m.id}`)))) return
  return list.run(() => (me ? loadWorkspaces() : load()))
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="done" tone="success">{{ done }}</UiAlert>
    <UiCard v-if="adding" title="Adicionar pessoa">
      <form class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="submit">
        <UiInput v-model="form.email" label="E-mail da pessoa" type="email" autocomplete="off" hint="Ela recebe um convite, mesmo que ainda não tenha conta." :error="add.state.fields.email" />
        <div>
          <UiCombobox v-model="form.role" label="Papel" :options="roleOptions" />
          <p class="mt-1.5 text-sm text-muted">{{ roleHints[form.role as Member['role']] }}</p>
        </div>
        <UiAlert v-if="add.state.error" tone="error" class="sm:col-span-2">{{ add.state.error }}</UiAlert>
        <div class="flex flex-wrap gap-2 sm:col-span-2">
          <UiButton type="submit" :busy="add.state.busy">Adicionar</UiButton>
          <UiButton variant="secondary" :disabled="add.state.busy" @click="adding = false">Cancelar</UiButton>
        </div>
      </form>
    </UiCard>

    <UiAlert v-if="list.state.error" tone="error">{{ list.state.error }}</UiAlert>
    <UiCard v-if="invites.length" title="Convites pendentes">
      <SelectBar v-if="canManage && invites.length > 1" v-slot="{ empty }" :selection="inviteSelection" :summary="`${invites.length} convites`" all-label="Todos os convites" card class="mb-2">
        <IconButton icon="trash" label="Cancelar os selecionados" tone="danger" :disabled="empty || list.state.busy" @click="cancel(inviteSelection.chosen.value)" />
      </SelectBar>
      <ul class="-my-3 divide-y divide-line">
        <li v-for="i in invites" :key="i.id">
          <component :is="inviteSelection.on.value ? 'label' : 'div'" class="flex items-center gap-3 py-3">
            <input v-if="inviteSelection.on.value" type="checkbox" class="size-5 shrink-0 accent-brand" :checked="inviteSelection.has(i.id)" @change="inviteSelection.toggle(i.id)" />
            <div class="min-w-0 flex-1">
              <p class="truncate font-medium" :title="i.email">{{ i.email }}</p>
              <p class="text-sm text-muted">{{ roleLabels[i.role] }} · {{ inviteStatus(i) }}</p>
            </div>
            <div v-if="canManage && !inviteSelection.on.value" class="-mr-2 flex shrink-0">
              <IconButton icon="refresh" :label="`Reenviar convite para ${i.email}`" tone="brand" :disabled="list.state.busy" @click="resend(i)" />
              <IconButton icon="trash" :label="`Cancelar convite de ${i.email}`" tone="danger" :disabled="list.state.busy" @click="cancel([i.id])" />
            </div>
          </component>
        </li>
      </ul>
    </UiCard>

    <UiCard>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0 flex-1 basis-56">
          <h2 class="font-semibold">Pessoas com acesso</h2>
          <p v-if="canManage" class="text-sm text-muted">Remover tira só o acesso a este workspace. A conta continua existindo.</p>
        </div>
        <UiButton v-if="canManage && !adding" @click="((adding = true), (done = ''))">Adicionar pessoa</UiButton>
      </div>
      <UiInput v-if="members.length > 6" v-model="search" label="Buscar" type="search" placeholder="Nome, e-mail ou papel" autocomplete="off" class="mb-3" />
      <SelectBar v-if="canManage && members.length > 2 && shown.length" v-slot="{ empty }" :selection="selection" :all-label="search.trim() ? 'Todas desta busca' : 'Todas, menos você'" :summary="countPeople(shown.length)" card class="mb-2">
        <IconButton icon="trash" label="Remover as selecionadas" tone="danger" :disabled="empty || list.state.busy" @click="removeMany" />
      </SelectBar>
      <p v-if="members.length && !shown.length" class="py-3 text-sm text-muted">Ninguém com este nome, e-mail ou papel.</p>
      <ul class="-my-3 divide-y divide-line">
        <li v-for="m in shown" :key="m.id" class="grid grid-cols-[minmax(0,1fr)_2.75rem] items-center gap-3 py-3 sm:grid-cols-[minmax(0,1fr)_11rem_2.75rem]" :class="selection.on.value && '!grid-cols-[1.25rem_minmax(0,1fr)]'">
          <input v-if="selection.on.value" type="checkbox" class="size-5 accent-brand" :aria-label="m.name" :disabled="isMe(m)" :checked="!isMe(m) && selection.has(m.id)" @change="selection.toggle(m.id)" />
          <div class="min-w-0">
            <p class="truncate font-medium">{{ m.name }}<span v-if="isMe(m)" class="text-muted"> (você)</span></p>
            <p class="truncate text-sm text-muted">{{ m.email }}</p>
          </div>
          <template v-if="!selection.on.value">
            <UiCombobox v-if="canManage" class="order-last col-span-2 sm:order-none sm:col-span-1" :model-value="roleOf(m)" :label="`Papel de ${m.name}`" hide-label :options="roleOptions" :disabled="list.state.busy" @update:model-value="setRole(m, $event)" />
            <p v-else class="order-last col-span-2 text-sm sm:order-none sm:col-span-1">{{ roleLabels[m.role] }}</p>
            <IconButton v-if="canManage || isMe(m)" :icon="isMe(m) ? 'exit' : 'trash'" :label="isMe(m) ? 'Sair deste workspace' : `Remover ${m.name}`" tone="danger" class="translate-x-2" :disabled="list.state.busy" @click="remove(m)" />
          </template>
        </li>
      </ul>
    </UiCard>
  </div>
</template>
