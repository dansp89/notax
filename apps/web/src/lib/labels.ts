import type { ComboboxOption } from '@notax/ui'
import type { Role } from './api'

export const roleLabels: Record<Role, string> = {
  owner: 'Proprietário',
  admin: 'Administrador',
  member: 'Membro',
  viewer: 'Leitor',
}

export const roleOptions: ComboboxOption[] = Object.entries(roleLabels).map(([value, label]) => ({ value, label }))

const dateTime = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
export const formatDateTime = (iso: string) => dateTime.format(new Date(iso))
