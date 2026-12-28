import type {} from 'sweetalert2' // declara os tipos do arquivo carregado abaixo
import { ApiError } from './api'

interface Question {
  title: string
  text?: string
  confirm: string
  danger?: boolean
  /** Para o que não tem volta: o texto que a pessoa precisa digitar. */
  typed?: string
}

/**
 * Confirma e executa uma ação em um SweetAlert. Um erro da API aparece na própria
 * janela, que continua aberta. Devolve true quando a ação termina.
 * O NotaX nunca usa alert, confirm ou prompt do navegador.
 */
export async function confirmAction(q: Question, action: () => Promise<unknown>): Promise<boolean> {
  // Versão sem CSS embutido: a política de segurança não aceita estilos injetados.
  const [{ default: Swal }] = await Promise.all([import('sweetalert2/dist/sweetalert2.js'), import('sweetalert2/dist/sweetalert2.css'), import('./dialog.css')])
  const result = await Swal.fire({
    title: q.title,
    text: q.text,
    icon: 'warning',
    confirmButtonText: q.confirm,
    cancelButtonText: 'Cancelar',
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
