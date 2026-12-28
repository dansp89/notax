<script setup lang="ts">
import { nextTick, onMounted, reactive, ref, watch } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type AccountingPackage, type Share, type ShareCreated } from '../../lib/api'
import { competenceTitle, formatCompetence, formatDateTime } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'
import ShareAccesses from './ShareAccesses.vue'

const props = defineProps<{ periodId?: string; package?: AccountingPackage }>()
const emit = defineEmits<{ done: [] }>()

const { items, cursor, state: list, reload, more } = usePagedList<Share>(() => (props.periodId ? `/shares?periodId=${props.periodId}` : '/shares'))
const { state, run } = useAction()
const form = reactive({ recipientEmail: '', days: '7', accesses: '10' })
const link = ref('')
const copied = ref(false)
const revoking = ref('') // link à espera de confirmação
const opened = ref('') // link com os acessos abertos
const card = ref<HTMLElement>()
onMounted(reload)

const days = [1, 3, 7, 15, 30, 90].map((n) => ({ value: String(n), label: n === 1 ? '1 dia' : `${n} dias` }))
const accesses = [1, 5, 10, 30, 100].map((n) => ({ value: String(n), label: n === 1 ? '1 acesso' : `${n} acessos` }))
const statuses: Record<Share['status'], string> = {
  active: 'Ativo',
  revoked: 'Revogado',
  expired: 'Vencido',
  blocked: 'Bloqueado por códigos errados',
  exhausted: 'Limite de acessos atingido',
}

watch(
  () => props.package,
  async (p) => {
    if (!p) return
    link.value = ''
    await nextTick()
    card.value?.scrollIntoView({ block: 'start', behavior: 'smooth' })
    card.value?.querySelector('input')?.focus({ preventScroll: true })
  },
)

const create = () =>
  run(async () => {
    const out = await api<ShareCreated>('POST', `/accounting/packages/${props.package!.id}/shares`, {
      recipientEmail: form.recipientEmail,
      expiresInDays: Number(form.days),
      maxAccesses: Number(form.accesses),
    })
    link.value = out.url
    copied.value = false
    form.recipientEmail = ''
    emit('done')
    await reload()
  })
async function copy() {
  try {
    await navigator.clipboard.writeText(link.value)
    copied.value = true
  } catch {
    card.value?.querySelector<HTMLInputElement>('input[readonly]')?.select()
  }
}
const revoke = (s: Share) =>
  run(async () => {
    const next = await api<Share>('POST', `/shares/${s.id}/revoke`)
    items.value = items.value.map((x) => (x.id === next.id ? next : x))
    revoking.value = ''
  })
</script>

<template>
  <LoadingShimmer v-if="!list.loaded && !list.error && !package" />
  <UiCard v-else-if="periodId && list.loaded && !items.length && !package && !link && !list.error" title="Compartilhar com a contabilidade">
    <p class="text-sm text-muted">Nenhum link ainda. Na aba Exportar, escolha um pacote e toque em Compartilhar.</p>
  </UiCard>
  <div v-else-if="items.length || package || link || list.error" ref="card" class="scroll-mt-4">
    <UiCard title="Compartilhar com a contabilidade">
      <UiAlert v-if="state.error || list.error" tone="error" class="mb-4">{{ state.error || list.error }}</UiAlert>

      <form v-if="package" class="mb-5 grid gap-4" novalidate @submit.prevent="create">
        <p class="text-sm text-muted">O contador verá só a versão {{ package.version }} de {{ formatCompetence(package.competence) }}. Para entrar, ele precisa do link e de um código enviado ao e-mail dele.</p>
        <UiInput v-model="form.recipientEmail" label="E-mail do contador" type="email" autocomplete="off" :error="state.fields.recipientEmail" />
        <div class="grid gap-4 sm:grid-cols-2">
          <UiCombobox v-model="form.days" label="Validade" :options="days" />
          <UiCombobox v-model="form.accesses" label="Limite de acessos" :options="accesses" />
        </div>
        <div class="flex flex-wrap gap-3">
          <UiButton type="submit" :busy="state.busy">Criar link</UiButton>
          <UiButton variant="secondary" @click="emit('done')">Cancelar</UiButton>
        </div>
      </form>

      <UiAlert v-if="link" tone="success" class="mb-5">
        <p class="font-medium">Link criado. Copie agora: ele não será mostrado de novo.</p>
        <div class="mt-3 grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
          <UiInput v-model="link" label="Link para o contador" readonly />
          <UiButton @click="copy">{{ copied ? 'Copiado' : 'Copiar link' }}</UiButton>
        </div>
      </UiAlert>

      <ul v-if="items.length" class="-my-3 divide-y divide-line">
        <li v-for="s in items" :key="s.id" class="py-3">
          <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <div class="min-w-0">
              <p class="font-medium break-all">{{ s.recipientEmail }}</p>
              <p class="text-sm" :class="s.status === 'active' ? 'text-brand' : 'text-muted'">
                {{ statuses[s.status] }}<template v-if="s.status === 'active'"> até {{ formatDateTime(s.expiresAt) }}</template>
              </p>
              <p class="text-sm text-muted">{{ competenceTitle(s.competence) }}, versão {{ s.packageVersion }} · {{ s.accessCount }} de {{ s.maxAccesses }} {{ s.maxAccesses === 1 ? 'acesso' : 'acessos' }}</p>
            </div>
            <div class="flex gap-2">
              <UiButton variant="secondary" :aria-expanded="opened === s.id" @click="opened = opened === s.id ? '' : s.id">Acessos</UiButton>
              <template v-if="s.status !== 'revoked' && s.status !== 'expired'">
                <UiButton v-if="revoking !== s.id" variant="danger" @click="revoking = s.id">Revogar</UiButton>
                <UiButton v-else variant="danger" :busy="state.busy" @click="revoke(s)">Confirmar</UiButton>
              </template>
            </div>
          </div>
          <ShareAccesses v-if="opened === s.id" :share-id="s.id" />
        </li>
      </ul>
      <UiButton v-if="cursor" variant="secondary" class="mt-4" :busy="list.busy" @click="more">Carregar mais</UiButton>
    </UiCard>
  </div>
</template>
