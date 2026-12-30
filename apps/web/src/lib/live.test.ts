import { afterEach, expect, test } from 'bun:test'
import { api, ApiError } from './api'
import { expire, forget, live, once, prefetch, settled, type Source } from './live'

const realFetch = globalThis.fetch
afterEach(() => {
  forget()
  globalThis.fetch = realFetch
})
const settle = () => new Promise((r) => setTimeout(r, 5))
/** Cada pedido espera a resposta que o teste mandar. */
function server<T>(key = 'k') {
  const calls: { reply: (v: T) => void; fail: (e: unknown) => void }[] = []
  const source: Source<T> = { key, load: () => new Promise((reply, fail) => calls.push({ reply, fail })) }
  return { calls, source }
}

test('mostra o que já conhece e depois só o que mudou', async () => {
  const { calls, source } = server<number>()
  const shown: number[] = []
  const first = live(source, (v) => shown.push(v))
  calls[0]!.reply(1)
  await first
  await live(source, (v) => shown.push(v)) // não espera o servidor
  expect(shown).toEqual([1, 1])
  calls[1]!.reply(1)
  await settle()
  expect(shown).toEqual([1, 1])
  await live(source, (v) => shown.push(v))
  calls[2]!.reply(2)
  await settle()
  expect(shown).toEqual([1, 1, 1, 2])
})

test('uma alteração descarta a cópia e as respostas a caminho', async () => {
  const { calls, source } = server<string>()
  prefetch(source)
  calls[0]!.reply('antes')
  await settle()
  const shown: string[] = []
  await once(source)
  await live(source, (v) => shown.push(v))
  await live(source, (v) => shown.push(v))
  expect(calls.length).toBe(2)
  globalThis.fetch = (async () => new Response(null, { status: 204 })) as unknown as typeof fetch
  await api('POST', '/x')
  calls[1]!.reply('resposta velha')
  await settle()
  expect(shown).toEqual(['antes', 'antes'])
  const again = live(source, (v) => shown.push(v))
  calls[2]!.reply('depois')
  await again
  expect(shown.at(-1)).toBe('depois')
})

test('o que foi adiantado serve à tela sem repetir o pedido', async () => {
  const { calls, source } = server<number>()
  prefetch(source, source)
  const shown: number[] = []
  const open = live(source, (v) => shown.push(v)) // abriu antes de a resposta chegar
  calls[0]!.reply(7)
  await open
  expect([shown, calls.length]).toEqual([[7], 1])
})

test('perder o acesso apaga a cópia; ficar sem conexão, não', async () => {
  const { calls, source } = server<number>()
  prefetch(source)
  calls[0]!.reply(1)
  await settle()
  await live(source, () => {})
  await live(source, () => {})
  calls[1]!.fail(new ApiError(0, 'NETWORK_ERROR', 'm'))
  await settle()
  await live(source, () => {})
  calls[2]!.fail(new ApiError(404, 'NOT_FOUND', 'm'))
  await settle()
  const open = live(source, () => {}).catch((e: ApiError) => e.status)
  calls[3]!.fail(new ApiError(404, 'NOT_FOUND', 'm'))
  expect(await open).toBe(404)
})

test('quem recebe os dados não altera a cópia', async () => {
  const { calls, source } = server<{ n: number }>()
  prefetch(source)
  calls[0]!.reply({ n: 1 })
  await settle()
  ;(await once(source)).n = 9
  expect((await once(source)).n).toBe(1)
})

test('atualizar busca tudo de novo e avisa quando não conseguiu', async () => {
  const { calls, source } = server<string>()
  const first = once(source)
  calls[0]!.reply('antes')
  expect(await first).toBe('antes')
  expire()
  const shown: string[] = []
  await live(source, (v) => shown.push(v))
  const done = settled()
  calls[1]!.reply('depois')
  expect(await done).toBe(true)
  expect(shown).toEqual(['antes', 'depois'])
  void live(source, () => {})
  const failed = settled()
  calls[2]!.fail(new ApiError(0, 'NETWORK_ERROR', 'sem conexão'))
  expect(await failed).toBe(false)
})
