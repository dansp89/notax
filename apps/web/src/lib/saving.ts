import { computed, onScopeDispose, reactive, shallowReactive } from 'vue'
import { keyboardOpen } from './keyboard'

interface Saver {
  dirty: () => boolean
  /** Devolve false quando algo não foi aceito. O formulário mostra o motivo. */
  save: () => Promise<boolean>
  discard: () => void
}

/** Os formulários abertos. A barra de salvar é uma só para todos. */
const savers = shallowReactive(new Set<Saver>())
export const saving = reactive({ busy: false, result: '' as '' | 'saved' | 'failed' })
export const hasChanges = computed(() => [...savers].some((s) => s.dirty()))

/** Registra um formulário: ao mudar, a barra aparece, e Ctrl+S passa a salvá-lo. */
export function useSave(saver: Saver) {
  savers.add(saver)
  onScopeDispose(() => savers.delete(saver))
}

let timer: ReturnType<typeof setTimeout> | undefined
export async function saveAll() {
  const changed = [...savers].filter((s) => s.dirty())
  if (saving.busy || !changed.length) return
  clearTimeout(timer)
  // Fecha o teclado, para o resultado aparecer.
  if (keyboardOpen.value) (document.activeElement as HTMLElement | null)?.blur()
  saving.busy = true
  saving.result = ''
  let ok = false
  try {
    ok = true
    for (const s of changed) ok = (await s.save()) && ok
  } catch (e) {
    ok = false
    throw e
  } finally {
    saving.busy = false
    saving.result = ok ? 'saved' : 'failed'
    if (ok) timer = setTimeout(() => (saving.result = ''), 3000)
  }
}

export function discardAll() {
  for (const s of savers) if (s.dirty()) s.discard()
  saving.result = ''
}

/** Ctrl+S (ou Cmd+S) salva o que mudou. Em um formulário de envio, equivale ao botão dele. */
export function onSaveKey(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey || event.key.toLowerCase() !== 's') return
  event.preventDefault()
  if (event.repeat || document.querySelector('.swal2-container')) return
  if (hasChanges.value) return void saveAll()
  const form = document.activeElement?.closest('form')
  if (form?.querySelector('[type=submit]:not(:disabled)')) form.requestSubmit()
}
