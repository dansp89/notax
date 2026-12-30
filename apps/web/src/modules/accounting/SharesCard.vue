<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import SelectBar from '../../components/SelectBar.vue'
import { api, type AccountingPackage, type FiscalPeriod, type Share, type ShareCreated, type ShareLink } from '../../lib/api'
import { competenceTitle, formatCompetence, formatDateTime } from '../../lib/labels'
import { confirmAction } from '../../lib/dialog'
import { live, one } from '../../lib/live'
import { confirmBulk, useSelection } from '../../lib/selection'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'
import ShareAccesses from './ShareAccesses.vue'

const props = defineProps<{ periodId?: string; package?: AccountingPackage }>()
const emit = defineEmits<{ done: [] }>()

const filters = reactive({ q: '', competence: '', status: '' })
const filtered = computed(() => Object.values(filters).some((v) => v.trim()))
const active = computed(() => Object.fromEntries(Object.entries({ ...filters, periodId: props.periodId ?? '' }).filter(([, v]) => v.trim())))
const { items, cursor, state: list, reload, more } = usePagedList<Share>(() => {
  const query = new URLSearchParams(active.value).toString()
  return `/shares${query && `?${query}`}`
})
const { state, run } = useAction()
const form = reactive({ recipientEmail: '', days: '7', accesses: '10' })
const link = ref<{ id: string; url: string; isNew: boolean }>() // link aberto na tela
const copied = ref(false)
const again = ref<Share>() // entrega que vai ganhar um link novo
const target = computed(() =>
  props.package ?? (again.value && { id: again.value.packageId, version: again.value.packageVersion, competence: again.value.competence }),
)
const opened = ref('') // link com os acessos abertos
const card = ref<HTMLElement>()
onMounted(reload)

const situations = [
  { value: '', label: 'Todas' },
  { value: 'active', label: 'Ativos' },
  { value: 'ended', label: 'Não funcionam mais' },
  { value: 'expired', label: 'Vencidos' },
  { value: 'revoked', label: 'Revogados' },
  { value: 'blocked', label: 'Bloqueados' },
  { value: 'exhausted', label: 'Sem acessos restantes' },
]
const months = ref([{ value: '', label: 'Todos' }])
onMounted(() => {
  if (props.periodId) return
  const show = (l: { items: FiscalPeriod[] }) => void (months.value = [months.value[0]!, ...l.items.map((p) => ({ value: p.competence, label: competenceTitle(p.competence) }))])
  live(one<{ items: FiscalPeriod[] }>('/fiscal-periods?limit=100'), show).catch(() => {}) // os outros filtros continuam
})
let timer: ReturnType<typeof setTimeout> | undefined
watch(filters, () => {
  selection.reset()
  clearTimeout(timer)
  timer = setTimeout(reload, 300)
})
onBeforeUnmount(() => clearTimeout(timer))

const days = [1, 3, 7, 15, 30, 90].map((n) => ({ value: String(n), label: n === 1 ? '1 dia' : `${n} dias` }))
const accesses = [1, 5, 10, 30, 100].map((n) => ({ value: String(n), label: n === 1 ? '1 acesso' : `${n} acessos` }))
const tones: Record<Share['status'], string> = { active: 'text-success', revoked: 'text-danger', expired: 'text-warning', blocked: 'text-danger', exhausted: 'text-warning' }
const statuses: Record<Share['status'], string> = {
  active: 'Ativo',
  revoked: 'Revogado',
  expired: 'Vencido',
  blocked: 'Bloqueado por códigos errados',
  exhausted: 'Limite de acessos atingido',
}

watch(
  () => props.package,
  (p) => p && (again.value = undefined),
)
watch(
  () => (again.value ?? props.package)?.id,
  async (id) => {
    if (!id) return
    link.value = undefined
    await nextTick()
    card.value?.scrollIntoView({ block: 'start', behavior: 'smooth' })
    card.value?.querySelector('input')?.focus({ preventScroll: true })
  },
)

const create = () =>
  run(async () => {
    const out = await api<ShareCreated>('POST', `/accounting/packages/${target.value!.id}/shares`, {
      recipientEmail: form.recipientEmail,
      expiresInDays: Number(form.days),
      maxAccesses: Number(form.accesses),
    })
    link.value = { id: out.share.id, url: out.url, isNew: true }
    copied.value = false
    close()
    await reload()
  })
function close() {
  form.recipientEmail = ''
  again.value = undefined
  emit('done')
}
function renew(s: Share) {
  emit('done')
  form.recipientEmail = s.recipientEmail
  again.value = s
}
function show(s: Share) {
  if (link.value?.id === s.id) return void (link.value = undefined)
  return run(async () => {
    const { url } = await api<ShareLink>('POST', `/shares/${s.id}/link`)
    link.value = { id: s.id, url, isNew: false }
    copied.value = false
  })
}
async function copy() {
  try {
    await navigator.clipboard.writeText(link.value!.url)
    copied.value = true
  } catch {
    card.value?.querySelector<HTMLInputElement>('input[readonly]')?.select()
  }
}
const alive = (s: Share) => s.status !== 'revoked' && s.status !== 'expired'
const links = (n: number) => (n === 1 ? '1 link' : `${n.toLocaleString('pt-BR')} links`)
async function change(question: { title: string; text: string; confirm: string }, action: () => Promise<unknown>) {
  if (await confirmAction({ ...question, danger: true }, action)) await reload()
}
const REVOKE = 'O acesso termina na hora, também para quem já entrou.'
const DELETE = 'O acesso termina e o registro de acessos sai junto. Não dá para desfazer. O pacote continua guardado.'
const revoke = (s: Share) => change({ title: 'Revogar este link?', text: `${s.recipientEmail}. ${REVOKE}`, confirm: 'Revogar' }, () => api('POST', `/shares/${s.id}/revoke`))
const remove = (s: Share) => change({ title: 'Apagar este link?', text: `${s.recipientEmail}. ${DELETE}`, confirm: 'Apagar' }, () => api('POST', '/shares/bulk', { action: 'delete', ids: [s.id], expected: 1 }))

const selection = useSelection(() => items.value.map((s) => s.id))
const many = (action: 'revoke' | 'delete') =>
  run(async () => {
    const [verb, text] = action === 'revoke' ? ['Revogar', REVOKE] : ['Apagar', DELETE]
    const done = await confirmBulk(
      '/shares/bulk',
      { action, ...(selection.all.value ? { filter: active.value } : { ids: selection.chosen.value }) },
      ({ count, skipped }) => ({ title: `${verb} ${links(count)}?`, text: `${skipped ? `${links(skipped)} já não ${skipped === 1 ? 'vale' : 'valem'}. ` : ''}${text}`, confirm: verb!, danger: true }),
      action === 'revoke' ? 'Nenhum destes links ainda vale.' : 'Estes links já saíram.',
    )
    if (done) selection.stop()
    await reload()
  })
</script>

<template>
  <LoadingShimmer v-if="!list.loaded && !list.error && !target" />
  <UiCard v-else-if="periodId && list.loaded && !items.length && !filtered && !target && !link && !list.error" title="Compartilhar com a contabilidade">
    <p class="text-sm text-muted">Nenhum link ainda. Na aba Exportar, escolha um pacote e toque em Compartilhar.</p>
  </UiCard>
  <div v-else-if="items.length || filtered || target || link || list.error" ref="card" class="scroll-mt-4">
    <UiCard title="Compartilhar com a contabilidade">
      <UiAlert v-if="state.error || list.error" tone="error" class="mb-4">{{ state.error || list.error }}</UiAlert>

      <form v-if="target" class="mb-5 grid gap-4" novalidate @submit.prevent="create">
        <p class="text-sm text-muted">O contador verá só a versão {{ target.version }} de {{ formatCompetence(target.competence) }}. Para entrar, ele precisa do link e de um código enviado ao e-mail dele.</p>
        <UiInput v-model="form.recipientEmail" label="E-mail do contador" type="email" autocomplete="off" :error="state.fields.recipientEmail" />
        <div class="grid gap-4 sm:grid-cols-2">
          <UiCombobox v-model="form.days" label="Validade" :options="days" />
          <UiCombobox v-model="form.accesses" label="Limite de acessos" :options="accesses" />
        </div>
        <div class="flex flex-wrap gap-3">
          <UiButton type="submit" :busy="state.busy">Criar link</UiButton>
          <UiButton variant="secondary" @click="close">Cancelar</UiButton>
        </div>
      </form>

      <div v-if="!periodId && (items.length || filtered)" class="mb-3 grid grid-cols-2 gap-3 md:grid-cols-[minmax(0,1fr)_11rem_13rem]" role="search">
        <div class="col-span-2 md:col-span-1"><UiInput v-model="filters.q" label="Buscar" type="search" placeholder="E-mail do contador" maxlength="200" autocomplete="off" /></div>
        <UiCombobox v-model="filters.competence" label="Mês" :options="months" />
        <UiCombobox v-model="filters.status" label="Situação" :options="situations" />
      </div>
      <SelectBar v-if="items.length" v-slot="{ empty }" :selection="selection" :all-label="filtered ? 'Todos com estes filtros' : 'Todos os links'" :summary="`${cursor ? 'Mais de ' : ''}${links(items.length)}`" card>
        <IconButton icon="ban" label="Revogar os selecionados" tone="danger" :disabled="empty || state.busy" @click="many('revoke')" />
        <IconButton icon="trash" label="Apagar os selecionados" tone="danger" :disabled="empty || state.busy" @click="many('delete')" />
      </SelectBar>
      <p v-if="filtered && list.loaded && !items.length" class="py-3 text-sm text-muted">Nenhum link com estes filtros.</p>
      <ul v-if="items.length" class="-mb-3 divide-y divide-line">
        <li v-for="s in items" :key="s.id" class="py-3">
          <component :is="selection.on.value ? 'label' : 'div'" class="flex flex-wrap items-center gap-x-3 gap-y-1" :class="selection.on.value && 'cursor-pointer'">
            <input v-if="selection.on.value" type="checkbox" class="size-5 shrink-0 accent-brand" :checked="selection.has(s.id)" @change="selection.toggle(s.id)" />
            <div class="min-w-0 flex-1 basis-56">
              <p class="truncate font-medium" :title="s.recipientEmail">{{ s.recipientEmail }}</p>
              <p class="text-sm" :class="tones[s.status]">
                {{ statuses[s.status] }}<template v-if="s.status === 'active'"> até {{ formatDateTime(s.expiresAt) }}</template>
              </p>
              <p class="text-sm text-muted">{{ competenceTitle(s.competence) }}, versão {{ s.packageVersion }} · {{ s.accessCount }} de {{ s.maxAccesses }} {{ s.maxAccesses === 1 ? 'acesso' : 'acessos' }}</p>
              <p class="text-sm text-muted">Criado por {{ s.createdByName ?? 'usuário removido' }} · {{ formatDateTime(s.createdAt) }}</p>
            </div>
            <!-- Uma coluna fixa por ação: os ícones ficam alinhados entre as linhas. -->
            <div v-if="!selection.on.value" class="-mr-2 ml-auto grid grid-cols-[repeat(4,2.75rem)]">
              <IconButton v-if="s.status === 'active' && s.hasLink" icon="link" :label="link?.id === s.id ? 'Ocultar link' : 'Ver link'" tone="brand" :aria-expanded="link?.id === s.id" :disabled="state.busy" @click="show(s)" />
              <IconButton v-else icon="plus" label="Novo link" tone="brand" @click="renew(s)" />
              <IconButton icon="history" label="Acessos" :aria-expanded="opened === s.id" @click="opened = opened === s.id ? '' : s.id" />
              <IconButton v-if="alive(s)" icon="ban" label="Revogar" tone="danger" @click="revoke(s)" />
              <span v-else />
              <IconButton icon="trash" label="Apagar" tone="danger" @click="remove(s)" />
            </div>
          </component>
          <div v-if="link?.id === s.id" class="mt-3 rounded-xl border border-line p-3">
            <p v-if="link.isNew" class="mb-3 text-sm font-medium text-success">Link criado. Copie e envie ao contador.</p>
            <UiInput :model-value="link.url" label="Link para o contador" readonly />
            <div class="mt-3 flex flex-wrap gap-2">
              <UiButton @click="copy">{{ copied ? 'Copiado' : 'Copiar link' }}</UiButton>
              <a :href="link.url" target="_blank" rel="noopener" class="inline-flex min-h-12 items-center justify-center rounded-xl bg-brand/12 px-5 font-semibold text-brand transition hover:bg-brand/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand">Abrir</a>
            </div>
            <p class="mt-3 text-sm text-muted">Para entrar, é preciso o código enviado a {{ s.recipientEmail }}.</p>
          </div>
          <p v-else-if="s.status === 'active' && !s.hasLink" class="mt-2 text-sm text-muted">Criado antes de o NotaX guardar os links: este não pode ser mostrado. O que você já enviou continua valendo.</p>
          <ShareAccesses v-if="opened === s.id" :share-id="s.id" />
        </li>
      </ul>
      <UiButton v-if="cursor" variant="secondary" class="mt-4" :busy="list.busy" @click="more">Carregar mais</UiButton>
    </UiCard>
  </div>
</template>
