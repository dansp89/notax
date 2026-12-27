import type { ComboboxOption } from '@notax/ui'
import type { DocumentSummary, Role } from './api'

export const roleLabels: Record<Role, string> = {
  owner: 'Proprietário',
  admin: 'Administrador',
  member: 'Membro',
  viewer: 'Leitor',
}

export const systemRoleLabels = { develop: 'Develop', super_admin: 'Superadministrador' }

export const roleHints: Record<Role, string> = {
  owner: 'Faz tudo no workspace, inclusive definir quem acessa.',
  admin: 'Cuida das notas, dos fechamentos e das entregas ao contador. Não define quem acessa.',
  member: 'Captura e revisa notas.',
  viewer: 'Só vê as notas e baixa os arquivos. Não altera nada.',
}

export const roleOptions: ComboboxOption[] = Object.entries(roleLabels).map(([value, label]) => ({ value, label }))

/** Formata o decimal exato recebido da API, sem convertê-lo para ponto flutuante. */
export function formatDecimal(value: string, minFraction = 0): string {
  const [whole = '0', fraction = ''] = value.split('.')
  const digits = fraction.replace(/0+$/, '').padEnd(minFraction, '0')
  return whole.replace(/\B(?=(\d{3})+$)/g, '.') + (digits && `,${digits}`)
}
export const formatMoney = (value: string) => `R$ ${formatDecimal(value, 2)}`

/** Converte o valor digitado ("1.234,56" ou "1234.56") para o decimal da API. Nulo: inválido. */
export function parseMoney(input: string): string | null {
  const s = input.replace(/^\s*R\$/, '').replace(/\s/g, '')
  if (/^\d{1,13}(,\d{1,2})?$/.test(s) || /^\d{1,3}(\.\d{3})+(,\d{1,2})?$/.test(s)) return s.replaceAll('.', '').replace(',', '.')
  return /^\d{1,13}\.\d{1,2}$/.test(s) ? s : null
}

/** Datas sem horário são locais ao documento: não passam por fuso. */
export const formatDate = (date: string) => date.split('-').reverse().join('/')
const months = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro']
/** "2026-01" vira "janeiro de 2026", para o meio de uma frase. */
export const formatCompetence = (c: string) => `${months[Number(c.slice(5)) - 1] ?? c.slice(5)} de ${c.slice(0, 4)}`
/** "Janeiro de 2026", para títulos e listas. */
export const competenceTitle = (c: string) => formatCompetence(c).replace(/^./, (l) => l.toUpperCase())
export const countPeople = (n: number) => `${n} ${n === 1 ? 'pessoa' : 'pessoas'}`
export const formatTaxId = (id: string) =>
  id.length === 14 ? id.replace(/^(.{2})(.{3})(.{3})(.{4})(.{2})$/, '$1.$2.$3/$4-$5') : id.length === 11 ? id.replace(/^(.{3})(.{3})(.{3})(.{2})$/, '$1.$2.$3-$4') : id
export const formatAccessKey = (key: string) => key.replace(/(.{4})(?=.)/g, '$1 ')

export const issuerLabel = (d: DocumentSummary) => d.issuerName ?? (d.issuerTaxId ? `CNPJ/CPF ${formatTaxId(d.issuerTaxId)}` : 'Emitente não informado')

export const fieldLabels: Record<string, string> = {
  issueDate: 'data de emissão',
  totalAmount: 'valor total',
  issuerName: 'emitente',
  notes: 'observações',
  reviewed: 'revisão',
}

/** Tabela tPag do leiaute; códigos novos são exibidos como estão. */
const payments: Record<string, string> = {
  '01': 'Dinheiro', '02': 'Cheque', '03': 'Cartão de crédito', '04': 'Cartão de débito', '05': 'Crédito loja',
  '10': 'Vale alimentação', '11': 'Vale refeição', '12': 'Vale presente', '13': 'Vale combustível', '15': 'Boleto',
  '16': 'Depósito', '17': 'Pix', '18': 'Transferência ou carteira digital', '19': 'Fidelidade ou cashback', '90': 'Sem pagamento', '99': 'Outros',
}
export const paymentLabel = (code: string) => payments[code] ?? `Código ${code}`

const taxes: Record<string, string> = { IBS_UF: 'IBS estadual', IBS_MUN: 'IBS municipal' }
export const taxLabel = (tax: string) => taxes[tax] ?? tax

const pendings: Record<string, string> = {
  MISSING_DATA: 'Sem os dados completos da nota',
  MISSING_XML: 'Sem o arquivo original da nota', // só em pacotes antigos
  MISSING_TOTAL: 'Valor total não informado',
  MISSING_ISSUE_DATE: 'Data de emissão não informada',
  MANUAL_DATA: 'Com dados informados manualmente',
  FISCAL_STATUS_UNKNOWN: 'Sem protocolo de autorização',
  ITEMS_TOTAL_MISMATCH: 'Soma dos itens diferente do total',
  CANCELLED: 'Cancelada, fora dos totais',
  SEFAZ_NOTICE: 'Com aviso na página da SEFAZ',
}
export const pendingLabel = (code: string) => pendings[code] ?? code
export const authorizationLabel = (d: DocumentSummary) =>
  d.fiscalStatusSource === 'sefaz_page'
    ? 'Autorizada, segundo a página da SEFAZ.'
    : d.signatureVerified
      ? 'Autorizada, segundo o protocolo contido na nota. A assinatura digital do emitente foi conferida.'
      : 'Autorizada, segundo o protocolo contido na nota. A assinatura digital não foi conferida.'
export const countNotes = (n: number) => (n === 1 ? '1 nota' : `${n.toLocaleString('pt-BR')} notas`)

const dateTime = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
export const formatDateTime = (iso: string) => dateTime.format(new Date(iso))
