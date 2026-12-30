import type { Role } from './api'
import { fieldLabels, formatCompetence, formatDate, formatMoney, roleLabels } from './labels'

const methods: Record<string, string> = { access_key: 'chave de acesso', qr_code: 'QR Code', xml: 'arquivo' }
const actions: Record<string, string> = {
  'capture.created': 'Capturou a nota',
  'capture.completed': 'Completou a nota',
  'capture.duplicate': 'Capturou novamente',
  'document.created': 'Capturou uma nota',
  'document.completed': 'Completou uma nota',
  'document.updated': 'Alterou a nota',
  'document.deleted': 'Apagou uma nota',
  'document.lookup_completed': 'Recebeu os dados da SEFAZ',
  'document.lookup_failed': 'Consultou a SEFAZ, sem resultado',
  'document.file_downloaded': 'Baixou o arquivo original',
  'document.cancelled': 'Nota cancelada pelo emitente',
  'certificate.added': 'Cadastrou o certificado digital',
  'certificate.removed': 'Removeu o certificado digital',
  'distribution.updated': 'Configurou a busca automática',
  'distribution.requested': 'Pediu uma busca de notas',
  'period.closed': 'Fechou o mês',
  'period.closing_cancelled': 'Cancelou o fechamento do mês',
  'period.reopened': 'Reabriu o mês',
  'package.downloaded': 'Baixou o pacote contábil',
  'share.created': 'Compartilhou o pacote de',
  'share.link_viewed': 'Consultou o link do contador de',
  'share.deleted': 'Apagou o link do contador de',
  'share.revoked': 'Revogou o compartilhamento de',
  'workspace.created': 'Criou o workspace',
  'workspace.deleted': 'Apagou um workspace',
  'workspace.renamed': 'Renomeou o workspace',
  'user.super_admin_changed': 'Mudou o acesso de superadministrador',
  'demo.created': 'Criou a demonstração',
  'demo.removed': 'Apagou a demonstração',
  'workspace.pdf_changed': 'Mudou as opções do PDF',
  'workspace.image_changed': 'Trocou o logotipo do workspace',
  'workspace.image_removed': 'Removeu o logotipo do workspace',
  'member.added': 'Adicionou um membro',
  'member.invited': 'Convidou uma pessoa',
  'member.invite_canceled': 'Cancelou um convite',
  'member.joined': 'Aceitou o convite',
  'member.role_changed': 'Alterou o papel de um membro',
  'member.removed': 'Removeu um membro',
}

/** Descreve um registro. Ações desconhecidas aparecem pelo código, sem serem escondidas. */
export function describeActivity(action: string, details: Record<string, unknown>, method?: string | null): { title: string; notes: string[] } {
  let title = actions[action] ?? action
  const source = method ?? (typeof details.method === 'string' ? details.method : null)
  if (source) title += ` por ${methods[source] ?? source}`
  if (typeof details.competence === 'string') title += ` ${formatCompetence(details.competence)}`
  const notes: string[] = []
  if (typeof details.packageVersion === 'number') notes.push(`Versão ${details.packageVersion}`)
  if (typeof details.role === 'string') notes.push(`Papel: ${roleLabels[details.role as Role] ?? details.role}`)
  if (Array.isArray(details.replacedManualFields)) notes.push(`Substituiu dados manuais: ${details.replacedManualFields.map((f) => fieldLabels[f] ?? f).join(', ')}`)
  const changes = (details.changes ?? {}) as Record<string, { from: string | null; to: string | null }>
  for (const [field, { from, to }] of Object.entries(changes)) {
    if (field === 'reviewed') notes.push(to === 'true' ? 'Marcou como revisada' : 'Revisão desfeita')
    else if (field === 'notes') notes.push('Alterou as observações')
    else notes.push(`${capitalize(fieldLabels[field] ?? field)}: ${format(field, from)} → ${format(field, to)}`)
  }
  return { title, notes }
}

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

function format(field: string, value: string | null) {
  if (value === null) return 'vazio'
  return field === 'totalAmount' ? formatMoney(value) : field === 'issueDate' ? formatDate(value) : value
}
