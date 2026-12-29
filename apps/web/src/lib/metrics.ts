import type { Metrics } from './api'
import { formatCompetence, formatDate } from './labels'

export type Mode = 'mes' | 'ano' | 'anos' | 'datas'
export type Grouping = Metrics['by']
export interface View {
  mode: Mode
  month: string
  year: string
  from: string
  to: string
  issuer: string
  model: string
  /** Agrupamento do gráfico. Vazio: o mais claro para o período. */
  by: Grouping | ''
}
type Query = Record<string, unknown>

const pad = (n: number) => String(n).padStart(2, '0')
/** O dia no relógio de quem usa, sem passar por UTC. */
export const isoDay = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
export function daysBefore(today: Date, days: number) {
  return isoDay(new Date(today.getFullYear(), today.getMonth(), today.getDate() - days))
}
const lastDay = (month: string) => new Date(Number(month.slice(0, 4)), Number(month.slice(5)), 0).getDate()
export function shiftMonth(month: string, by: number) {
  return isoDay(new Date(Number(month.slice(0, 4)), Number(month.slice(5)) - 1 + by, 1)).slice(0, 7)
}

/** O endereço da página guarda os filtros. O que não faz sentido vira o padrão: o ano atual. */
export function readView(query: Query, today = new Date()): View {
  const text = (name: string, pattern: RegExp, fallback: string) => {
    const value = query[name]
    return typeof value === 'string' && pattern.test(value) ? value : fallback
  }
  const date = /^20\d\d-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/
  let from = text('de', date, daysBefore(today, 29))
  let to = text('ate', date, isoDay(today))
  if (from > to) [from, to] = [to, from]
  const view: View = {
    mode: text('ver', /^(mes|ano|anos|datas)$/, 'ano') as Mode,
    month: text('mes', /^20\d\d-(0[1-9]|1[0-2])$/, isoDay(today).slice(0, 7)),
    year: text('ano', /^20\d\d$/, String(today.getFullYear())),
    from,
    to,
    issuer: text('loja', /^[0-9A-Z]{11,14}$/, ''),
    model: text('tipo', /^(55|65|nfse)$/, ''),
    by: text('por', /^(day|week|month|year)$/, '') as View['by'],
  }
  if (!groupings(view).includes(view.by as Grouping)) view.by = ''
  return view
}

/** Os agrupamentos que dizem algo no período: nem uma coluna só, nem colunas demais. */
export function groupings(v: Pick<View, 'mode' | 'from' | 'to'>): Grouping[] {
  if (v.mode === 'mes') return ['day', 'week']
  if (v.mode === 'ano') return ['day', 'week', 'month']
  if (v.mode === 'anos') return ['month', 'year']
  const days = Math.round((Date.parse(v.to) - Date.parse(v.from)) / 86_400_000) + 1
  const all: [Grouping, boolean][] = [['day', days <= 366], ['week', days >= 8 && days <= 5 * 366], ['month', v.from.slice(0, 7) !== v.to.slice(0, 7)], ['year', v.from.slice(0, 4) !== v.to.slice(0, 4)]]
  return all.filter(([, fits]) => fits).map(([by]) => by)
}

export function viewQuery(v: View): Record<string, string> {
  const own: Record<string, string> = { mes: { mes: v.month }, ano: { ano: v.year }, anos: {}, datas: { de: v.from, ate: v.to } }[v.mode]
  return { ver: v.mode, ...own, ...(v.issuer && { loja: v.issuer }), ...(v.model && { tipo: v.model }), ...(v.by && { por: v.by }) }
}

export function metricsPath(v: View) {
  const range: Record<string, string> = {
    mes: { from: `${v.month}-01`, to: `${v.month}-${lastDay(v.month)}`, by: 'day' },
    ano: { from: `${v.year}-01-01`, to: `${v.year}-12-31`, by: 'month' },
    anos: { by: 'year' },
    datas: { from: v.from, to: v.to },
  }[v.mode]
  return `/accounting/metrics?${new URLSearchParams({ ...range, ...(v.by && { by: v.by }), ...(v.issuer && { issuer: v.issuer }), ...(v.model && { model: v.model }) })}`
}

/** "em dezembro de 2026", "em 2026", "de 01/12/2026 a 10/12/2026". */
export function periodText(v: View) {
  return { mes: `em ${formatCompetence(v.month)}`, ano: `em ${v.year}`, anos: 'em todos os anos', datas: `de ${formatDate(v.from)} a ${formatDate(v.to)}` }[v.mode]
}

/** Os valores são somados em centavos inteiros: ponto flutuante serve só para o desenho. */
const cents = (value: string) => {
  const [whole = '0', fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(2, '0').slice(0, 2))
}
export interface Difference {
  way: 'up' | 'down' | 'same'
  amount: string
  /** Nulo quando a variação é grande demais para um percentual dizer algo. */
  percent: string | null
}
export function difference(now: string, before: string): Difference | null {
  const [a, b] = [cents(now), cents(before)]
  if (!b) return null
  const gap = a > b ? a - b : b - a
  const percent = Number((gap * 1000n + b / 2n) / b) / 10
  const digits = String(gap).padStart(3, '0')
  return {
    way: a === b ? 'same' : a > b ? 'up' : 'down',
    amount: `${digits.slice(0, -2)}.${digits.slice(-2)}`,
    percent: percent > 999 ? null : percent < 0.1 ? 'menos de 0,1%' : `${percent.toLocaleString('pt-BR', { maximumFractionDigits: percent < 10 ? 1 : 0 })}%`,
  }
}

/** Com o que o total está sendo comparado. */
export function previousText(v: View, previous: NonNullable<Metrics['previous']>) {
  const until = previous.to
  if (v.mode === 'mes') return `${formatCompetence(previous.from.slice(0, 7))}${Number(until.slice(8)) < lastDay(until.slice(0, 7)) ? ` até o dia ${Number(until.slice(8))}` : ''}`
  if (v.mode === 'ano') return `${previous.from.slice(0, 4)}${until.endsWith('12-31') ? '' : ` até ${formatDate(until).slice(0, 5)}`}`
  return `o período anterior, de ${formatDate(previous.from)} a ${formatDate(until)}`
}

export function share(part: string, total: string) {
  const [p, t] = [Number(part), Number(total)]
  if (!t || !p) return '0%'
  const n = (p / t) * 100
  return n < 1 ? 'menos de 1%' : `${Math.round(n)}%`
}

/** Marcas redondas para o eixo, de zero até cobrir o maior valor. */
export function ticks(max: number): number[] {
  if (max <= 0) return [0]
  const rough = max / 4
  const power = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 2.5, 5, 10].map((n) => n * power).find((n) => n >= rough)!
  const count = Math.ceil(max / step - 1e-9)
  return Array.from({ length: count + 1 }, (_, i) => Number((i * step).toPrecision(12)))
}

/** "850", "1,5 mil", "2,3 mi": curto, para o eixo e o topo das colunas. */
export function shortMoney(n: number) {
  for (const [size, unit] of [[1e9, ' bi'], [1e6, ' mi'], [1e3, ' mil']] as const)
    if (n >= size) return `${(n / size).toLocaleString('pt-BR', { maximumFractionDigits: 1 })}${unit}`
  return n.toLocaleString('pt-BR', { maximumFractionDigits: n < 10 ? 2 : 0 })
}

const months = ['jan', 'fev', 'mar', 'abr', 'mai', 'jun', 'jul', 'ago', 'set', 'out', 'nov', 'dez']
const week = ['domingo', 'segunda', 'terça', 'quarta', 'quinta', 'sexta', 'sábado']
/** O nome de um ponto: curto para o eixo, completo para a leitura. */
export function pointNames(start: string, by: Grouping, manyYears: boolean, manyMonths = false) {
  const [year, month, day] = [start.slice(0, 4), start.slice(5, 7), start.slice(8)]
  if (by === 'year') return { label: year, title: year }
  const name = months[Number(month) - 1]!
  if (by === 'month') return { label: manyYears ? `${name}/${year.slice(2)}` : name, title: formatCompetence(start.slice(0, 7)) }
  const date = new Date(Number(year), Number(month) - 1, Number(day))
  const short = `${day}/${month}`
  if (by === 'week') return { label: short, title: `semana de ${formatDate(start)} a ${formatDate(isoDay(new Date(Number(year), Number(month) - 1, Number(day) + 6)))}` }
  return { label: manyMonths ? short : String(Number(day)), title: `${week[date.getDay()]}, ${formatDate(start)}` }
}


const weekdays = ['Segunda', 'Terça', 'Quarta', 'Quinta', 'Sexta', 'Sábado', 'Domingo']
/** 1 é segunda e 7 é domingo. */
export const weekdayNames = (n: number) => ({ label: weekdays[n - 1]!.slice(0, 3), title: weekdays[n - 1]! })
export const hourNames = (h: number) => ({ label: `${h}h`, title: `Das ${h}h às ${h === 23 ? 0 : h + 1}h` })
