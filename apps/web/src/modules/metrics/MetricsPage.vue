<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import ColumnChart, { type Column } from '../../components/ColumnChart.vue'
import IconButton from '../../components/IconButton.vue'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import RankBars, { type Bar } from '../../components/RankBars.vue'
import TabBar from '../../components/TabBar.vue'
import { ApiError, type Metrics, type MetricsOptions } from '../../lib/api'
import { competenceTitle, countNotes, formatCompetence, formatMoney, formatTaxId, paymentLabel } from '../../lib/labels'
import { live, one, prefetch } from '../../lib/live'
import { daysBefore, difference, groupings, hourNames, isoDay, metricsPath, periodText, pointNames, previousText, readView, share, shiftMonth, viewQuery, weekdayNames, type Grouping, type Mode, type View } from '../../lib/metrics'
import PatternCard from './PatternCard.vue'

const route = useRoute()
const router = useRouter()
const modes: { id: Mode; label: string }[] = [
  { id: 'mes', label: 'Mês' },
  { id: 'ano', label: 'Ano' },
  { id: 'anos', label: 'Todos os anos' },
  { id: 'datas', label: 'Datas' },
]
const today = new Date()
/** O endereço é a única fonte dos filtros: recarregar, voltar e guardar o link funcionam. */
const view = computed(() => readView(route.query, today))
const go = (change: Partial<View>, keep = false) => void router[keep ? 'push' : 'replace']({ query: viewQuery({ ...view.value, ...change }) })
const field = <K extends keyof View>(name: K) => computed({ get: () => view.value[name], set: (value: View[K]) => go({ [name]: value } as Partial<View>) })
/** Cada período tem os próprios agrupamentos: a troca volta ao mais claro. */
const changeMode = () => computed({ get: () => view.value.mode, set: (value: Mode) => go({ mode: value, by: '' }) })
const [mode, month, year, issuer, model] = [changeMode(), field('month'), field('year'), field('issuer'), field('model')]
/** Datas pela metade ficam só no campo, até fazerem sentido. */
const dates = ref({ from: view.value.from, to: view.value.to })
watch(view, (v) => (dates.value = { from: v.from, to: v.to }))
const typeDate = (name: 'from' | 'to', value: string) => {
  dates.value[name] = value
  const next = readView({ de: dates.value.from, ate: dates.value.to }, today)
  if (value && value === dates.value[name] && [next.from, next.to].includes(value)) go(dates.value)
}
const quick = [
  { label: '7 dias', days: 7 },
  { label: '30 dias', days: 30 },
  { label: '90 dias', days: 90 },
  { label: '12 meses', days: 365 },
].map((q) => ({ ...q, from: daysBefore(today, q.days - 1), to: isoDay(today) }))

const data = ref<Metrics>()
/** A que escolha os números na tela pertencem: durante uma troca, eles ainda são da anterior. */
const shown = ref<View>(view.value)
const options = ref<MetricsOptions>()
const busy = ref(false)
const error = ref('')
const chosen = ref('')
const path = computed(() => metricsPath(view.value))
async function load() {
  const asked = path.value
  const current = () => asked === path.value
  busy.value = true
  error.value = ''
  try {
    await live(one<Metrics>(asked), (m) => {
      if (!current()) return
      if (metricsPath(shown.value) !== asked) chosen.value = ''
      data.value = m
      shown.value = view.value
    })
    if (current() && step.value) prefetch(one(metricsPath({ ...view.value, ...move(-1) })))
  } catch (e) {
    if (!(e instanceof ApiError)) throw e
    if (current()) error.value = e.message
  } finally {
    if (current()) busy.value = false
  }
}
watch(path, load)
onMounted(() => {
  void load()
  // Sem as opções, os gráficos continuam funcionando.
  void live(one<MetricsOptions>('/accounting/metrics/options'), (o) => void (options.value = o)).catch(() => {})
})

const thisMonth = isoDay(today).slice(0, 7)
const unique = (list: string[]) => [...new Set(list)].sort().reverse()
const monthOptions = computed(() => unique([...(options.value?.competences ?? []), thisMonth, month.value]).map((m) => ({ value: m, label: competenceTitle(m) })))
const yearOptions = computed(() => unique([...(options.value?.competences ?? []).map((c) => c.slice(0, 4)), thisMonth.slice(0, 4), year.value]).map((y) => ({ value: y, label: y })))
const issuerOptions = computed(() => {
  const list = (options.value?.issuers ?? []).map((i) => ({ value: i.taxId, label: i.name ? i.name : formatTaxId(i.taxId) }))
  const repeated = new Set(list.map((i) => i.label).filter((l, n, all) => all.indexOf(l) !== n))
  for (const i of list) if (repeated.has(i.label)) i.label += ` (${formatTaxId(i.value)})` // filiais
  if (issuer.value && !list.some((i) => i.value === issuer.value)) list.push({ value: issuer.value, label: formatTaxId(issuer.value) })
  return [{ value: '', label: 'Todas' }, ...list]
})
const names: Record<string, string> = { '65': 'Cupons (NFC-e)', '55': 'Notas (NF-e)', nfse: 'Serviços (NFS-e)' }
const modelOptions = computed(() => [{ value: '', label: 'Todos' }, ...unique([...(options.value?.models ?? []), ...(model.value ? [model.value] : [])]).map((m) => ({ value: m, label: names[m] ?? m }))])
const hasModels = computed(() => modelOptions.value.length > 2 || !!model.value)

const step = computed(() => mode.value === 'mes' || mode.value === 'ano')
const move = (by: number): Partial<View> => (mode.value === 'mes' ? { month: shiftMonth(month.value, by) } : { year: String(Number(year.value) + by) })
const atEnd = computed(() => (mode.value === 'mes' ? month.value >= monthOptions.value[0]!.value : year.value >= yearOptions.value[0]!.value))

const filtered = computed(() => !!(issuer.value || model.value))
const newest = computed(() => options.value?.competences[0])
/** Diz em palavras se subiu ou desceu, e em relação a quê. */
const change = computed(() => {
  const m = data.value
  if (!m?.previous) return ''
  const before = previousText(shown.value, m.previous)
  const d = difference(m.totalAmount, m.previous.totalAmount)
  if (!d) return `Não há valores para comparar com ${before}.`
  if (d.way === 'same') return `Igual a ${before}.`
  return `${formatMoney(d.amount)} ${d.way === 'up' ? 'a mais' : 'a menos'} que ${before}${d.percent ? ` (${d.percent})` : ''}.`
})
const direction = computed(() => (data.value?.previous ? difference(data.value.totalAmount, data.value.previous.totalAmount)?.way : undefined))
const tiles = computed(() => {
  const m = data.value!
  return [
    { label: 'Notas', value: m.documentCount.toLocaleString('pt-BR') },
    { label: 'Média por nota', value: m.averageAmount ? formatMoney(m.averageAmount) : 'Sem valor' },
    { label: 'Lojas', value: m.issuerCount.toLocaleString('pt-BR') },
  ]
})
/** O que ficou de fora do total ou do gráfico, para os números nunca parecerem errados. */
const notices = computed(() => {
  const m = data.value!
  const list: string[] = []
  if (m.withoutTotalCount) list.push(`${countNotes(m.withoutTotalCount)} sem valor, fora do total.`)
  if (m.cancelledCount) list.push(`${countNotes(m.cancelledCount)} ${m.cancelledCount === 1 ? 'cancelada' : 'canceladas'}, fora do total.`)
  if ((m.by === 'day' || m.by === 'week') && Number(m.withoutDateAmount)) list.push(`${formatMoney(m.withoutDateAmount)} de notas sem o dia da emissão: estão no total, mas não no gráfico.`)
  return list
})

const groupNames: Record<Grouping, string> = { day: 'Dia', week: 'Semana', month: 'Mês', year: 'Ano' }
const groups = computed(() => groupings(shown.value))
const chart = computed(() => ({ day: { title: 'Valor por dia', unit: 'dia' }, week: { title: 'Valor por semana', unit: 'semana' }, month: { title: 'Valor por mês', unit: 'mês' }, year: { title: 'Valor por ano', unit: 'ano' } })[data.value!.by])
const columns = computed<Column[]>(() => {
  const m = data.value!
  const manyYears = m.series[0]?.start.slice(0, 4) !== m.series.at(-1)?.start.slice(0, 4)
  const manyMonths = m.series[0]?.start.slice(0, 7) !== m.series.at(-1)?.start.slice(0, 7)
  return m.series.map((p) => ({ key: p.start, ...pointNames(p.start, m.by, manyYears, manyMonths), value: Number(p.totalAmount), amount: formatMoney(p.totalAmount), note: countNotes(p.documentCount) }))
})
/** Abaixo do gráfico: a coluna escolhida ou, sem escolha, a maior. */
const reading = computed(() => {
  const picked = columns.value.find((c) => c.key === chosen.value)
  if (picked) return { lead: `${picked.title.replace(/^./, (l) => l.toUpperCase())}:`, column: picked }
  const best = columns.value.reduce((max, c) => (c.value > max.value ? c : max), columns.value[0]!)
  return best?.value ? { lead: `Maior ${chart.value.unit}: ${best.title.replace(/^semana /, '')}, com`, column: best } : null
})
const inside = computed(() => {
  const c = reading.value?.column
  if (!c || data.value!.by === 'day' || data.value!.by === 'week') return null
  const byYear = data.value!.by === 'year'
  return { label: byYear ? 'Ver mês a mês' : 'Ver dia a dia', full: `Ver ${c.title} ${byYear ? 'mês a mês' : 'dia a dia'}`, to: (byYear ? { mode: 'ano', year: c.key.slice(0, 4), by: '' } : { mode: 'mes', month: c.key.slice(0, 7), by: '' }) as Partial<View> }
})

type Part = Metrics['hours'][number] | Metrics['weekdays'][number]
const part = (p: Part, names: { label: string; title: string }): Column => ({ key: names.label, ...names, value: Number(p.totalAmount), amount: formatMoney(p.totalAmount), note: countNotes(p.documentCount) })
const weekdays = computed(() => data.value!.weekdays.map((w) => part(w, weekdayNames(w.weekday))))
const hours = computed(() => data.value!.hours.map((h) => part(h, hourNames(h.hour))))
const withoutTime = computed(() => {
  const n = data.value!.withoutTimeCount
  return n ? `${countNotes(n)} sem a hora da emissão, fora deste gráfico.` : ''
})

const stores = computed<Bar[]>(() =>
  data.value!.issuers.map((i) => ({
    key: i.taxId ?? '',
    title: i.name ?? (i.taxId ? `CNPJ/CPF ${formatTaxId(i.taxId)}` : 'Loja não informada'),
    value: Number(i.totalAmount),
    amount: formatMoney(i.totalAmount),
    note: `${share(i.totalAmount, data.value!.totalAmount)} do total · ${countNotes(i.documentCount)}`,
    pick: !issuer.value && i.taxId ? i.taxId : undefined,
  })),
)
const payments = computed<Bar[]>(() =>
  data.value!.payments.map((p) => ({
    key: p.method ?? '',
    title: p.method ? paymentLabel(p.method) : 'A nota não informa',
    value: Number(p.totalAmount),
    amount: formatMoney(p.totalAmount),
    note: `${share(p.totalAmount, data.value!.totalAmount)} do total · ${countNotes(p.documentCount)}`,
  })),
)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <!-- Sem caixa própria: as abas ficam presas no topo durante a tela inteira. -->
    <div role="search" aria-label="Filtros" class="contents">
      <TabBar v-model="mode" :tabs="modes" label="Período" />
      <div class="grid grid-cols-2 items-end gap-3 md:flex">
        <div v-if="step" class="col-span-2 flex min-w-0 flex-1 basis-64 items-end gap-1">
          <IconButton icon="back" :label="mode === 'mes' ? 'Mês anterior' : 'Ano anterior'" class="mb-0.5" @click="go(move(-1))" />
          <UiCombobox v-if="mode === 'mes'" v-model="month" class="min-w-0 flex-1" label="Mês" :options="monthOptions" />
          <UiCombobox v-else v-model="year" class="min-w-0 flex-1" label="Ano" :options="yearOptions" />
          <IconButton icon="next" :label="mode === 'mes' ? 'Próximo mês' : 'Próximo ano'" class="mb-0.5 disabled:opacity-30" :disabled="atEnd" @click="go(move(1))" />
        </div>
        <template v-if="mode === 'datas'">
          <UiInput :model-value="dates.from" class="min-w-0" label="De" type="date" min="2006-01-01" @update:model-value="typeDate('from', $event)" />
          <UiInput :model-value="dates.to" class="min-w-0" label="Até" type="date" min="2006-01-01" @update:model-value="typeDate('to', $event)" />
        </template>
        <UiCombobox v-model="issuer" class="min-w-0 flex-1 basis-56" :class="{ 'col-span-2': !hasModels }" label="Loja" :options="issuerOptions" />
        <UiCombobox v-if="hasModels" v-model="model" class="min-w-0 flex-1 basis-44" label="Tipo" :options="modelOptions" />
      </div>
      <div v-if="mode === 'datas'" class="grid grid-cols-2 gap-2 sm:flex" role="group" aria-label="Períodos prontos">
        <button
          v-for="q in quick"
          :key="q.days"
          type="button"
          :aria-pressed="view.from === q.from && view.to === q.to"
          class="min-h-11 cursor-pointer rounded-xl border border-line px-4 text-sm font-semibold text-muted transition active:scale-[.97] hover:text-ink focus-visible:outline-2 focus-visible:outline-brand aria-pressed:border-brand aria-pressed:bg-brand/12 aria-pressed:text-brand"
          @click="go({ from: q.from, to: q.to })"
        >
          Últimos {{ q.label }}
        </button>
      </div>
    </div>

    <UiAlert v-if="error" tone="error">
      {{ error }}
      <button type="button" class="ml-1 cursor-pointer font-medium underline" @click="load">Tentar novamente</button>
    </UiAlert>
    <div v-if="!data && !error" class="grid grid-cols-1 gap-5">
      <LoadingShimmer />
      <LoadingShimmer label="Carregando o gráfico"><span class="shimmer h-60" /></LoadingShimmer>
      <LoadingShimmer kind="rows" :count="4" label="Carregando as lojas" />
    </div>

    <div v-if="data" :id="`painel-${mode}`" class="grid grid-cols-1 gap-5 transition-opacity" :class="{ 'opacity-60': (busy && path !== metricsPath(shown)) || error }" :aria-busy="busy">
      <UiAlert v-if="!data.documentCount">
        Nenhuma nota {{ periodText(shown) }}{{ filtered ? ' com estes filtros' : '' }}.
        <button v-if="filtered" type="button" class="cursor-pointer font-medium text-brand underline" @click="go({ issuer: '', model: '' })">Limpar filtros</button>
        <button v-else-if="newest" type="button" class="cursor-pointer font-medium text-brand underline" @click="go({ mode: 'mes', month: newest })">Ver {{ formatCompetence(newest) }}</button>
        <RouterLink v-else :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar a primeira</RouterLink>
      </UiAlert>
      <template v-else>
        <UiCard>
          <p class="text-sm text-muted">Total das notas {{ periodText(shown) }}</p>
          <p class="mt-1 text-4xl font-bold tracking-tight break-words sm:text-5xl">{{ formatMoney(data.totalAmount) }}</p>
          <p v-if="change" class="mt-2 flex items-start gap-1.5 text-sm">
            <svg v-if="direction === 'up' || direction === 'down'" viewBox="0 0 24 24" class="mt-0.5 size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path :d="direction === 'up' ? 'M12 19V5M6 11l6-6 6 6' : 'M12 5v14M6 13l6 6 6-6'" />
            </svg>
            <span>{{ change }}</span>
          </p>
          <dl class="mt-5 grid grid-cols-2 gap-x-4 gap-y-3 border-t border-line pt-4 sm:grid-cols-3">
            <div v-for="t in tiles" :key="t.label">
              <dt class="text-sm text-muted">{{ t.label }}</dt>
              <dd class="text-lg font-semibold">{{ t.value }}</dd>
            </div>
          </dl>
          <ul v-if="notices.length" class="mt-4 grid gap-1 border-t border-line pt-4 text-sm text-muted">
            <li v-for="n in notices" :key="n">{{ n }}</li>
          </ul>
        </UiCard>

        <UiCard>
          <div class="mb-3 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <h2 class="font-semibold">{{ chart.title }} <span class="text-sm font-normal text-muted">em reais</span></h2>
            <div v-if="groups.length > 1" class="flex gap-1 rounded-xl bg-line/60 p-1" role="group" aria-label="Agrupar por">
              <button
                v-for="g in groups"
                :key="g"
                type="button"
                :aria-pressed="data.by === g"
                class="min-h-9 cursor-pointer rounded-lg px-3 text-sm font-semibold text-muted transition active:scale-[.97] hover:text-ink focus-visible:outline-2 focus-visible:outline-brand aria-pressed:bg-surface aria-pressed:text-brand aria-pressed:shadow-card"
                @click="go({ by: g })"
              >
                {{ groupNames[g] }}
              </button>
            </div>
          </div>
          <ColumnChart v-model="chosen" :columns="columns" :label="`${chart.title} ${periodText(shown)}`" />
          <div v-if="reading" class="mt-3 flex min-h-12 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t border-line pt-3">
            <p class="min-w-0 flex-1 basis-56 text-sm">{{ reading.lead }} <strong class="font-semibold">{{ reading.column.amount }}</strong> em {{ reading.column.note }}</p>
            <UiButton v-if="inside" variant="secondary" :aria-label="inside.full" @click="go(inside.to, true)">{{ inside.label }}</UiButton>
          </div>
          <details class="mt-3 border-t border-line pt-1">
            <summary class="min-h-11 cursor-pointer content-center rounded-lg text-sm font-medium text-brand focus-visible:outline-2 focus-visible:outline-brand">Ver os números em tabela</summary>
            <div class="max-h-96 overflow-auto">
              <table class="w-full text-sm">
                <thead class="sticky top-0 bg-surface text-left text-muted">
                  <tr><th scope="col" class="py-2 font-medium first-letter:uppercase">{{ chart.unit }}</th><th scope="col" class="py-2 text-right font-medium">Notas</th><th scope="col" class="py-2 pl-4 text-right font-medium">Valor</th></tr>
                </thead>
                <tbody class="divide-y divide-line tabular-nums">
                  <tr v-for="(c, i) in columns" :key="c.key">
                    <th scope="row" class="py-2 text-left font-normal first-letter:uppercase">{{ c.title }}</th>
                    <td class="py-2 text-right">{{ data.series[i]?.documentCount }}</td>
                    <td class="py-2 pl-4 text-right whitespace-nowrap">{{ c.amount }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </details>
        </UiCard>

        <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
          <PatternCard title="Dias da semana" :columns="weekdays" lead="Dia com maior valor" />
          <PatternCard title="Horários" :columns="hours" lead="Horário com maior valor" :notice="withoutTime" />
          <UiCard title="Onde foi gasto" :class="!payments.length && 'lg:col-span-2'">
            <RankBars :key="path" :bars="stores" hint="Ver só esta loja" @pick="go({ issuer: $event }, true)" />
            <p v-if="data.issuerCount > stores.length" class="mt-2 text-sm text-muted">As {{ stores.length }} maiores de {{ data.issuerCount.toLocaleString('pt-BR') }} lojas.</p>
          </UiCard>
          <UiCard v-if="payments.length" title="Como foi pago">
            <RankBars :bars="payments" />
          </UiCard>
        </div>
      </template>
    </div>
  </div>
</template>
