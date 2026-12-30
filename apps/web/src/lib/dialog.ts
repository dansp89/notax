import type {} from 'sweetalert2' // declara os tipos do arquivo carregado abaixo
import { ApiError } from './api'

export interface Question {
  title: string
  text?: string
  confirm: string
  /** O outro botão, quando "Cancelar" confundiria. */
  cancel?: string
  danger?: boolean
  /** Para o que não tem volta: o texto que a pessoa precisa digitar. */
  typed?: string
}

// Versão sem CSS embutido: a política de segurança não aceita estilos injetados.
async function load() {
  const [{ default: Swal }] = await Promise.all([import('sweetalert2/dist/sweetalert2.js'), import('sweetalert2/dist/sweetalert2.css'), import('./dialog.css')])
  return Swal
}

/** Aviso que só precisa ser lido. */
export async function notify(title: string) {
  await (await load()).fire({ title, icon: 'info', confirmButtonText: 'Entendi', heightAuto: false })
}

/**
 * Confirma e executa uma ação em um SweetAlert. Um erro da API aparece na própria
 * janela, que continua aberta. Devolve true quando a ação termina.
 * O NotaX nunca usa alert, confirm ou prompt do navegador.
 */
export async function confirmAction(q: Question, action: () => Promise<unknown>): Promise<boolean> {
  const Swal = await load()
  const result = await Swal.fire({
    title: q.title,
    text: q.text,
    icon: 'warning',
    confirmButtonText: q.confirm,
    cancelButtonText: q.cancel ?? 'Cancelar',
    showCancelButton: true,
    reverseButtons: true,
    focusCancel: !q.typed,
    ...(q.typed && { input: 'text' as const, inputLabel: `Para confirmar, digite: ${q.typed}`, inputAttributes: { autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false' } }),
    heightAuto: false,
    customClass: { confirmButton: q.danger ? 'dialog-danger' : '' },
    showLoaderOnConfirm: true,
    allowOutsideClick: () => !Swal.isLoading(),
    allowEscapeKey: () => !Swal.isLoading(),
    preConfirm: async (value?: string) => {
      if (q.typed && value?.trim() !== q.typed) {
        Swal.showValidationMessage('O texto não confere.')
        return false
      }
      try {
        await action()
        return true
      } catch (e) {
        Swal.showValidationMessage(e instanceof ApiError ? e.message : 'Não foi possível concluir. Tente novamente.')
        return false
      }
    },
  })
  return result.isConfirmed
}
