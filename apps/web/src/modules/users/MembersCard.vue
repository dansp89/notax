<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import { api, ApiError, type Invite, type Member } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { formatDateTime, roleHints, roleLabels, roleOptions } from '../../lib/labels'
import { all, live } from '../../lib/live'
import { onShown } from '../../lib/onShown'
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
const cancel = (i: Invite) =>
  list.run(async () => {
    await api('DELETE', `${base}/invites/${i.id}`)
    await load()
  })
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
      <ul class="-my-3 divide-y divide-line">
        <li v-for="i in invites" :key="i.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
          <div class="min-w-0">
            <p class="font-medium break-all">{{ i.email }}</p>
            <p class="text-sm text-muted">{{ roleLabels[i.role] }} · {{ inviteStatus(i) }}</p>
          </div>
          <div v-if="canManage" class="flex gap-1">
            <UiButton variant="secondary" :disabled="list.state.busy" :aria-label="`Reenviar convite para ${i.email}`" @click="resend(i)">Reenviar</UiButton>
            <UiButton variant="danger" :disabled="list.state.busy" :aria-label="`Cancelar convite de ${i.email}`" @click="cancel(i)">Cancelar</UiButton>
          </div>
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
      <ul class="-my-3 divide-y divide-line">
        <li v-for="m in members" :key="m.id" class="grid grid-cols-1 gap-3 py-3 sm:grid-cols-[minmax(0,1fr)_11rem_6.5rem] sm:items-center">
          <div class="min-w-0">
            <p class="truncate font-medium">{{ m.name }}<span v-if="isMe(m)" class="text-muted"> (você)</span></p>
            <p class="truncate text-sm text-muted">{{ m.email }}</p>
          </div>
          <UiCombobox v-if="canManage" :model-value="roleOf(m)" :label="`Papel de ${m.name}`" hide-label :options="roleOptions" :disabled="list.state.busy" @update:model-value="setRole(m, $event)" />
          <p v-else class="text-sm">{{ roleLabels[m.role] }}</p>
          <UiButton v-if="canManage || isMe(m)" variant="danger" class="justify-self-start" :disabled="list.state.busy" @click="remove(m)">
            {{ isMe(m) ? 'Sair' : 'Remover' }}
          </UiButton>
        </li>
      </ul>
    </UiCard>
  </div>
</template>
