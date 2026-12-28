<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import StatusPill from '../../components/StatusPill.vue'
import { api, type EmailServer } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { saveAll, useSave } from '../../lib/saving'
import { session } from '../../lib/session'
import { once, one } from '../../lib/live'
import { useAction } from '../../lib/useAction'

const securities = [
  { value: 'starttls', label: 'STARTTLS (porta 587)' },
  { value: 'tls', label: 'SSL/TLS (porta 465)' },
  { value: 'none', label: 'Sem criptografia' },
]
const usualPorts: Record<string, string> = { starttls: '587', tls: '465' }

const server = ref<EmailServer>()
const blank = { host: '', port: '', security: 'starttls', username: '', password: '', fromName: '', fromEmail: '' }
const form = reactive({ ...blank })
const saved = (): typeof blank => {
  const s = server.value!
  return { host: s.host, port: String(s.port), security: s.security, username: s.username, password: '', fromName: s.fromName, fromEmail: s.fromEmail }
}
const { state, run } = useAction()
const show = (s: EmailServer) => {
  server.value = s
  Object.assign(form, saved())
}
onMounted(() => run(async () => show(await once(one<EmailServer>('/platform/email/server')))))

/** Trocar a segurança acompanha a porta, se ela era a habitual. */
const security = computed({
  get: () => form.security,
  set: (value) => {
    if (form.port === (usualPorts[form.security] ?? form.port)) form.port = usualPorts[value] ?? form.port
    form.security = value
  },
})
const changed = computed(() => !!server.value && JSON.stringify(form) !== JSON.stringify(saved()))
const input = () => ({ ...form, port: Number(form.port) || 0 })
const save = () => {
  done.value = ''
  return run(async () => show(await api<EmailServer>('PUT', '/platform/email/server', input())))
}
useSave({ dirty: () => changed.value, save, discard: () => Object.assign(form, saved()) })

const to = ref(session.user?.email ?? '')
const done = ref('')
const testing = ref<'connection' | 'message'>()
/** O teste usa o que está na tela, mesmo sem salvar. */
async function test(kind: 'connection' | 'message') {
  done.value = ''
  testing.value = kind
  const draft = changed.value ? input() : undefined
  await run(async () => {
    if (kind === 'connection') await api('POST', '/platform/email/test-connection', { server: draft })
    else await api('POST', '/platform/email/test-message', { to: to.value, server: draft })
    done.value = kind === 'connection' ? 'Conexão aceita. O servidor respondeu e aceitou os dados.' : `Mensagem entregue ao servidor. Confira a caixa de entrada de ${to.value}.`
    if (draft) done.value += ' Falta salvar.'
  })
  testing.value = undefined
}
const restore = () =>
  confirmAction(
    { title: 'Remover esta configuração?', text: 'Os e-mails voltam a sair pelo servidor definido na instalação (variáveis SMTP).', confirm: 'Remover', danger: true },
    async () => show(await api<EmailServer>('DELETE', '/platform/email/server')),
  )
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiCard>
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <h2 class="mr-auto font-semibold">Servidor de e-mail</h2>
        <StatusPill v-if="server" :tone="server.source === 'custom' ? 'brand' : 'neutral'">{{ server.source === 'custom' ? 'Definido aqui' : 'Definido na instalação' }}</StatusPill>
      </div>
      <LoadingShimmer v-if="!server && !state.error" kind="form" :count="6" />
      <form v-if="server" class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="saveAll">
        <UiInput v-model="form.host" label="Servidor" autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="smtp.exemplo.com" :error="state.fields.host" />
        <div class="grid items-start gap-4 sm:grid-cols-[minmax(0,1fr)_7rem]">
          <div>
            <UiCombobox v-model="security" label="Segurança" :options="securities" />
            <p v-if="state.fields.security" role="alert" class="mt-1.5 text-sm text-danger">{{ state.fields.security }}</p>
          </div>
          <UiInput v-model="form.port" label="Porta" inputmode="numeric" autocomplete="off" :error="state.fields.port" />
        </div>
        <UiInput v-model="form.username" label="Usuário" autocomplete="off" autocapitalize="none" spellcheck="false" hint="Em branco, se o servidor não pede." :error="state.fields.username" />
        <UiInput
          v-model="form.password"
          label="Senha"
          type="password"
          autocomplete="new-password"
          :hint="server.passwordSet ? 'Já guardada. Em branco, continua a mesma.' : 'Alguns provedores exigem uma senha de aplicativo.'"
          :error="state.fields.password"
        />
        <UiInput v-model="form.fromName" label="Nome do remetente" autocomplete="off" maxlength="120" :error="state.fields.fromName" />
        <UiInput v-model="form.fromEmail" label="E-mail do remetente" type="email" autocomplete="off" :error="state.fields.fromEmail" />
        <button type="submit" class="hidden" tabindex="-1">Salvar</button>
      </form>
      <UiButton v-if="server?.source === 'custom'" variant="danger" class="mt-4 -ml-3" @click="restore">Remover esta configuração</UiButton>
    </UiCard>

    <UiCard v-if="server" title="Testar">
      <div class="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]">
        <UiInput v-model="to" label="Enviar teste para" type="email" autocomplete="off" />
        <UiButton :busy="testing === 'message'" :disabled="state.busy || !to" @click="test('message')">{{ testing === 'message' ? 'Enviando…' : 'Enviar teste' }}</UiButton>
        <UiButton variant="secondary" :busy="testing === 'connection'" :disabled="state.busy" @click="test('connection')">{{ testing === 'connection' ? 'Conectando…' : 'Testar conexão' }}</UiButton>
      </div>
      <p v-if="state.fields.to" role="alert" class="mt-1.5 text-sm text-danger">{{ state.fields.to }}</p>
    </UiCard>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-else-if="Object.keys(state.fields).length" tone="error">Confira os campos indicados.</UiAlert>
    <UiAlert v-if="done" tone="success">{{ done }}</UiAlert>
  </div>
</template>
