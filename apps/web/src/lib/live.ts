import { api, ApiError, currentScope, listAll, setChangeHandler, type RequestOptions } from './api'

/**
 * O servidor pode estar longe: cada pedido custa uma ida e volta. Aqui ficam as
 * últimas respostas, só na memória e só até a página fechar, para que uma tela já
 * vista apareça na hora e se atualize logo depois.
 */
export interface Source<T> {
  key: string
  load: () => Promise<T>
}
export const one = <T>(path: string, options?: RequestOptions): Source<T> => ({
  key: `${options?.workspaceId ?? currentScope()} ${path}`,
  load: () => api<T>('GET', path, undefined, options),
})
/** Todas as páginas de uma listagem. */
export const all = <T>(path: string): Source<T[]> => ({ key: `${currentScope()} todas ${path}`, load: () => listAll<T>(path) })

const LIMIT = 200
const RECENT = 60_000
const JUST_NOW = 5_000
interface Saved {
  text: string
  at: number
  /** Adiantada e ainda não mostrada. */
  ahead: boolean
}
const saved = new Map<string, Saved>()
const flying = new Map<string, Promise<string>>()
let version = 0

/** Esquece tudo. As respostas que ainda estão a caminho também deixam de valer. */
export function forget() {
  version++
  saved.clear()
  flying.clear()
}
const listeners = new Set<() => void>()
/** Avisa depois de cada alteração feita por esta página. */
export function onChange(listener: () => void) {
  listeners.add(listener)
  return () => void listeners.delete(listener)
}
setChangeHandler(() => {
  forget()
  for (const l of listeners) l()
})

function load<T>({ key, load }: Source<T>, ahead = false): Promise<string> {
  const running = flying.get(key)
  if (running) return running
  const started = version
  const request = load()
    .then(
      (data) => {
        const text = JSON.stringify(data)
        if (started === version) {
          saved.delete(key)
          saved.set(key, { text, at: Date.now(), ahead })
          if (saved.size > LIMIT) saved.delete(saved.keys().next().value!)
        }
        return text
      },
      (e: unknown) => {
        // Apagado ou sem acesso: a cópia não pode continuar aparecendo.
        if (started === version && e instanceof ApiError && e.status >= 400 && e.status < 500) saved.delete(key)
        throw e
      },
    )
    .finally(() => {
      if (flying.get(key) === request) flying.delete(key)
    })
  flying.set(key, request)
  return request
}

/**
 * Mostra na hora o que já se conhece e chama "show" de novo se o servidor tiver algo
 * diferente. Sem nada guardado, espera a resposta, e a falha é de quem chamou.
 */
export async function live<T>(source: Source<T>, show: (data: T) => void): Promise<void> {
  const known = saved.get(source.key)
  if (!known) return show(JSON.parse(await load(source)) as T)
  show(JSON.parse(known.text) as T)
  const fresh = known.ahead && Date.now() - known.at < JUST_NOW
  known.ahead = false
  if (fresh) return
  const started = version
  void load(source).then(
    // Uma alteração feita nesse meio-tempo é mais nova que esta resposta.
    (text) => started === version && text !== known.text && show(JSON.parse(text) as T),
    () => {},
  )
}

/** Para formulários: uma única resposta, recente, que não muda enquanto a pessoa digita. */
export async function once<T>(source: Source<T>): Promise<T> {
  const known = saved.get(source.key)
  return JSON.parse(known && Date.now() - known.at < RECENT ? known.text : await load(source)) as T
}

/** Busca antes de a tela abrir. Uma falha aqui não importa: a tela tenta de novo. */
export function prefetch(...sources: Source<unknown>[]) {
  for (const s of sources) if (!saved.has(s.key)) load(s, true).catch(() => {})
}

/** Tudo o que se conhece passa a ser antigo: continua aparecendo até a resposta nova chegar. */
export function expire() {
  for (const s of saved.values()) {
    s.at = 0
    s.ahead = false
  }
}

/** Espera os pedidos em andamento. Devolve false se algum falhou. */
export const settled = async () => (await Promise.allSettled(flying.values())).every((r) => r.status === 'fulfilled')
