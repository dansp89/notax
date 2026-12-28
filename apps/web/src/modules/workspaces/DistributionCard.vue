<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, reactive, ref, useId } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import ListSection from '../../components/ListSection.vue'
import StatusPill from '../../components/StatusPill.vue'
import { api, type NfeDistribution, type NfePending, type Page } from '../../lib/api'
import { countNotes, formatDate, formatDateTime, formatMoney, formatTaxId } from '../../lib/labels'
import { onShown } from '../../lib/onShown'
import { saveAll, useSave } from '../../lib/saving'
import { useAction } from '../../lib/useAction'

const props = defineProps<{ workspaceId: string }>()
const scope = { workspaceId: props.workspaceId }
const fileId = useId()

const data = ref<NfeDistribution>()
const pending = ref<NfePending[]>([])
const file = ref<File>()
const password = ref('')
const replacing = ref(false)
const removing = ref(false)
const form = reactive({ enabled: false, intervalHours: '6', acknowledge: false })
const load = useAction()
const certificate = useAction()
const options = useAction()
const search = useAction()

const intervals = [1, 3, 6, 12, 24].map((h) => ({ value: String(h), label: h === 1 ? 'A cada hora' : h === 24 ? 'Uma vez por dia' : `A cada ${h} horas` }))
const expired = computed(() => !!data.value?.certificate && new Date(data.value.certificate.validUntil) < new Date())
const changed = computed(
  () => !!data.value && (form.enabled !== data.value.enabled || Number(form.intervalHours) !== data.value.intervalHours || form.acknowledge !== data.value.acknowledge),
)
const pendingLabels = { waiting: 'Só o resumo', acknowledged: 'Aguardando a nota', failed: 'Ciência recusada' }

let timer: ReturnType<typeof setTimeout> | undefined
const stop = () => clearTimeout(timer)
onBeforeUnmount(stop)
onDeactivated(stop)

/** As opções só acompanham o servidor quando a pessoa não as está editando. */
function show(next: NfeDistribution, reset = !changed.value) {
  data.value = next
  if (reset) Object.assign(form, { enabled: next.enabled, intervalHours: String(next.intervalHours), acknowledge: next.acknowledge })
  stop()
  if (next.running) timer = setTimeout(() => void refresh().catch(() => {}), 3000)
}
async function refresh() {
  show(await api<NfeDistribution>('GET', '/nfe/distribution', undefined, scope))
  pending.value = data.value?.pendingCount ? (await api<Page<NfePending>>('GET', '/nfe/distribution/pending?limit=50', undefined, scope)).items : []
}
onShown(() => load.run(refresh))

const send = () =>
  certificate.run(async () => {
    const body = new FormData()
    if (file.value) body.append('file', file.value)
    body.append('password', password.value)
    try {
      show(await api<NfeDistribution>('PUT', '/nfe/certificate', body, scope), true)
    } finally {
      password.value = ''
    }
    file.value = undefined
    replacing.value = false
  })
const remove = () =>
  certificate.run(async () => {
    show(await api<NfeDistribution>('DELETE', '/nfe/certificate', undefined, scope), true)
    removing.value = false
  })
const save = () =>
  options.run(async () => {
    show(await api<NfeDistribution>('PUT', '/nfe/distribution', { ...form, intervalHours: Number(form.intervalHours) }, scope), true)
  })
useSave({ dirty: () => changed.value, save, discard: () => data.value && show(data.value, true) })
const run = () => search.run(async () => show(await api<NfeDistribution>('POST', '/nfe/distribution/run', undefined, scope)))
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="load.state.error" tone="error">{{ load.state.error }}</UiAlert>
    <template v-if="!data && !load.state.error">
      <LoadingShimmer />
      <LoadingShimmer />
    </template>
    <template v-if="data">
      <UiAlert v-if="!data.available" tone="error">A busca automática está desligada nesta instalação. Quem administra pode ligá-la em Instalação, na aba Notas.</UiAlert>
      <UiAlert>
        Busca na SEFAZ as notas eletrônicas (NF-e) que os fornecedores emitem para o CNPJ da empresa. Cupons (NFC-e) não vêm por aqui: a SEFAZ não oferece essa busca.
        Para eles, leia o QR Code ou digite a chave em <RouterLink :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar</RouterLink>.
      </UiAlert>

      <UiCard title="Certificado digital">
        <div class="grid gap-4">
          <div v-if="data.certificate" class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="font-medium break-words">{{ data.certificate.holder }}</p>
              <p class="text-sm text-muted">CNPJ {{ formatTaxId(data.certificate.cnpj) }}</p>
              <p class="text-sm" :class="expired ? 'text-danger' : 'text-muted'">{{ expired ? 'Venceu em' : 'Válido até' }} {{ formatDateTime(data.certificate.validUntil) }}</p>
            </div>
            <StatusPill :tone="expired ? 'danger' : 'brand'">{{ expired ? 'Vencido' : 'Cadastrado' }}</StatusPill>
          </div>
          <form v-if="!data.certificate || replacing" class="grid gap-4" novalidate @submit.prevent="send">
            <div>
              <label :for="fileId" class="mb-1.5 block text-sm font-medium">Arquivo do certificado A1 (.pfx ou .p12)</label>
              <input
                :id="fileId"
                type="file"
                accept=".pfx,.p12,application/x-pkcs12"
                class="w-full rounded-xl border border-field/60 bg-surface p-2 text-sm file:mr-3 file:min-h-9 file:cursor-pointer file:rounded-lg file:border-0 file:bg-brand/12 file:px-3 file:font-medium file:text-brand focus:outline-2 focus:outline-brand"
                :aria-invalid="!!certificate.state.fields.file"
                @change="file = ($event.target as HTMLInputElement).files?.[0]"
              />
              <p v-if="certificate.state.fields.file" class="mt-1.5 text-sm text-danger" role="alert">{{ certificate.state.fields.file }}</p>
            </div>
            <UiInput
              v-model="password"
              label="Senha do certificado"
              type="password"
              autocomplete="off"
              hint="Usada só para abrir o arquivo. Ela não é guardada, e o certificado fica cifrado no servidor."
              :error="certificate.state.fields.password"
            />
            <div class="flex flex-wrap gap-3">
              <UiButton type="submit" :busy="certificate.state.busy" :disabled="!file">Cadastrar certificado</UiButton>
              <UiButton v-if="replacing" variant="secondary" @click="replacing = false">Cancelar</UiButton>
            </div>
          </form>
          <template v-else>
            <div v-if="removing" class="grid gap-3">
              <p>Remover o certificado desliga a busca automática. As notas já importadas continuam aqui.</p>
              <div class="flex flex-wrap gap-3">
                <UiButton :busy="certificate.state.busy" @click="remove">Remover certificado</UiButton>
                <UiButton variant="secondary" @click="removing = false">Cancelar</UiButton>
              </div>
            </div>
            <div v-else class="flex flex-wrap gap-3">
              <UiButton variant="secondary" @click="replacing = true">Trocar</UiButton>
              <UiButton variant="secondary" @click="removing = true">Remover</UiButton>
            </div>
          </template>
          <UiAlert v-if="certificate.state.error" tone="error">{{ certificate.state.error }}</UiAlert>
        </div>
      </UiCard>

      <UiCard v-if="data.certificate" title="Configurações da busca">
        <form class="grid gap-4" novalidate @submit.prevent="saveAll">
          <label class="flex min-h-11 cursor-pointer items-center gap-3">
            <input v-model="form.enabled" type="checkbox" class="size-5 shrink-0 accent-brand" />
            <span>Buscar notas automaticamente</span>
          </label>
          <UiCombobox v-model="form.intervalHours" label="Frequência" :options="intervals" />
          <label class="flex min-h-11 cursor-pointer items-start gap-3">
            <input v-model="form.acknowledge" type="checkbox" class="mt-0.5 size-5 shrink-0 accent-brand" />
            <span>
              Registrar a Ciência da Operação para receber a nota completa
              <span class="block text-sm text-muted">
                Declara à SEFAZ, em nome da empresa, que ela sabe da nota. Sem isso, a SEFAZ costuma entregar só o resumo. Não confirma a compra, mas a empresa pode
                precisar confirmar ou recusar a operação depois. Consulte a contabilidade antes de ligar.
              </span>
            </span>
          </label>
          <UiAlert v-if="options.state.error" tone="error">{{ options.state.error }}</UiAlert>
          <button type="submit" class="hidden" tabindex="-1">Salvar</button>
        </form>
      </UiCard>

      <UiCard v-if="data.certificate" title="Situação">
        <div class="grid gap-3" aria-live="polite">
          <p v-if="data.running">Buscando notas na SEFAZ…</p>
          <template v-else>
            <template v-if="data.lastRunAt">
              <p>Última busca em {{ formatDateTime(data.lastRunAt) }}<template v-if="data.lastStatus === 'ok'">: {{ data.lastImported ? `${countNotes(data.lastImported)} completas` : 'nenhuma nota nova' }}</template>.</p>
              <UiAlert v-if="data.lastMessage" :tone="data.lastStatus === 'ok' ? undefined : 'error'">{{ data.lastMessage }}</UiAlert>
            </template>
            <p v-else>Nenhuma busca feita ainda. A primeira traz as notas dos últimos 90 dias.</p>
            <p v-if="data.nextRunAt" class="text-sm text-muted">Próxima busca em {{ formatDateTime(data.nextRunAt) }}.</p>
            <p v-if="data.allowedAt" class="text-sm text-muted">A SEFAZ aceita uma nova busca a partir de {{ formatDateTime(data.allowedAt) }}.</p>
          </template>
          <UiAlert v-if="search.state.error" tone="error">{{ search.state.error }}</UiAlert>
          <UiButton class="justify-self-start" :busy="search.state.busy" :disabled="data.running || !!data.allowedAt || !data.available || expired" @click="run">Buscar agora</UiButton>
        </div>
      </UiCard>

      <ListSection v-if="pending.length" title="Notas só com o resumo" :count="data.pendingCount">
        <li v-for="p in pending" :key="p.id" class="flex items-center justify-between gap-4 px-4 py-3">
          <div class="min-w-0">
            <p class="truncate font-medium">{{ p.issuerName }}</p>
            <p class="text-sm text-muted">{{ formatDate(p.issueDate) }}<template v-if="p.message"> · {{ p.message }}</template></p>
          </div>
          <div class="shrink-0 text-right">
            <p class="font-medium tabular-nums">{{ formatMoney(p.totalAmount) }}</p>
            <StatusPill :tone="p.status === 'failed' ? 'danger' : 'neutral'">{{ pendingLabels[p.status] }}</StatusPill>
          </div>
        </li>
      </ListSection>
    </template>
  </div>
</template>
