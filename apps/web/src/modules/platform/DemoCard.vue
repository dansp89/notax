<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type DemoCreated, type DemoTotals } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { loadWorkspaces } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const totals = ref<DemoTotals>()
const created = ref<DemoCreated>()
const password = ref('')
const removed = ref(false)
const copied = ref('')
const { state, run } = useAction()
const load = () => run(async () => void (totals.value = await api<DemoTotals>('GET', '/platform/demo')))
onMounted(load)

const exists = computed(() => !!totals.value?.users)
const summary = computed(() => {
  const t = totals.value!
  return `${t.users} contas, ${t.workspaces} workspaces, ${t.notes} notas e ${t.packages} pacotes.`
})
/** Notas de contas reais só são apagadas depois deste aviso. */
const loss = computed(() => {
  const n = totals.value?.realNotes ?? 0
  return n ? ` Isso inclui ${n === 1 ? '1 nota que uma conta real incluiu' : `${n} notas que contas reais incluíram`} nos workspaces do demo.` : ''
})

async function make(replace: boolean) {
  removed.value = false
  created.value = await api<DemoCreated>('POST', '/platform/demo', { password: password.value, replace, force: replace && !!loss.value })
  totals.value = created.value.totals
  password.value = ''
  copied.value = ''
  await loadWorkspaces()
}
const create = () => run(() => make(false))
/** Uma senha recusada aparece no campo; os outros erros, na própria janela. */
async function recreate() {
  await load()
  if (state.error) return
  await confirmAction({ title: 'Recriar a demonstração?', text: `A atual é apagada e outra é criada, com as datas de hoje e outra senha.${loss.value}`, confirm: 'Recriar', danger: true }, () => make(true))
}
async function remove() {
  await load()
  if (state.error) return
  removed.value = await confirmAction({ title: 'Apagar a demonstração?', text: `Contas, workspaces, notas e arquivos do demo são apagados. Seus dados reais não mudam.${loss.value}`, confirm: 'Apagar', danger: true }, async () => {
    totals.value = await api<DemoTotals>('DELETE', `/platform/demo${loss.value ? '?force=true' : ''}`)
    created.value = undefined
    await loadWorkspaces()
  })
}
async function copy(what: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = what
  } catch {
    copied.value = '' // sem permissão para copiar: o texto continua na tela
  }
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiCard title="Demonstração">
      <p class="text-sm text-muted">Contas, workspaces, notas, meses e links fictícios, para mostrar ou testar o NotaX. Nada é consultado na SEFAZ, e nenhuma conta do demo administra a instalação.</p>
      <LoadingShimmer v-if="!totals && !state.error" kind="lines" :count="2" class="mt-4" />
      <template v-if="totals">
        <p v-if="exists" class="mt-4 font-medium">Contém {{ summary }}</p>
        <form v-else class="mt-4 grid gap-4" novalidate @submit.prevent="create">
          <div class="sm:max-w-sm">
            <UiInput v-model="password" label="Senha das contas do demo (opcional)" type="password" autocomplete="new-password" hint="Em branco, o NotaX sorteia uma." :error="state.fields.password" />
          </div>
          <div><UiButton type="submit" :busy="state.busy">{{ state.busy ? 'Criando…' : 'Criar demonstração' }}</UiButton></div>
        </form>
        <div v-if="exists" class="mt-4 flex flex-wrap gap-3">
          <UiButton variant="secondary" :disabled="state.busy" @click="recreate">Recriar</UiButton>
          <UiButton variant="danger" :disabled="state.busy" @click="remove">Apagar demonstração</UiButton>
        </div>
        <p v-if="exists && !created" class="mt-3 text-sm text-muted">A senha só aparece ao criar. Se você a perdeu, recrie a demonstração.</p>
      </template>
      <UiButton v-else-if="state.error" variant="secondary" class="mt-4" @click="load">Tentar de novo</UiButton>
    </UiCard>

    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-if="removed && !exists" tone="success">Demonstração apagada.</UiAlert>

    <UiCard v-if="created" title="Como entrar">
      <UiAlert tone="success">Demonstração criada. Guarde a senha e o link agora: eles não serão mostrados de novo.</UiAlert>
      <div class="mt-4 grid gap-4">
        <div class="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-3">
          <UiInput v-model="created.password" label="Senha de todas as contas" readonly />
          <UiButton variant="secondary" @click="copy('password', created.password)">{{ copied === 'password' ? 'Copiada' : 'Copiar' }}</UiButton>
        </div>
        <ul class="divide-y divide-line">
          <li v-for="a in created.accounts" :key="a.email" class="py-3">
            <p class="font-medium break-all select-all">{{ a.email }}</p>
            <p class="text-sm text-muted">{{ a.about }}</p>
          </li>
        </ul>
        <div class="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-3">
          <UiInput v-model="created.shareUrl" label="Link do portal do contador" readonly />
          <UiButton variant="secondary" @click="copy('link', created.shareUrl)">{{ copied === 'link' ? 'Copiado' : 'Copiar' }}</UiButton>
        </div>
        <p class="text-sm text-muted">O portal pede um código enviado a um e-mail fictício. Ele só pode ser lido com um servidor de e-mail de testes.</p>
      </div>
    </UiCard>
  </div>
</template>
