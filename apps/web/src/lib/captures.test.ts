import { afterEach, beforeEach, expect, test } from 'bun:test'
import { ApiError } from './api'
import { capture, discard, onSent, pending, retry, syncCaptures } from './captures'
import { platform, setPlatform, type NativePlatform, type PendingCapture } from './platform'
import { serverOrigin, session } from './session'
import { ulid } from './ulid'

const realFetch = globalThis.fetch
const web = platform
let rows: Map<string, { capture: PendingCapture; content: string }>
let requests: { url: string; key: string | null; workspace: string | null; body: unknown }[]
let reply: (body: { value?: string }) => Response | Promise<Response>

const accepted = () => Response.json({ outcome: 'created', document: { id: 'D' } }, { status: 201 })
const failure = (status: number, code = 'X', message = 'm') => Response.json({ error: { code, message } }, { status })
const offline = () => Promise.reject(new TypeError('offline'))

beforeEach(() => {
  rows = new Map()
  requests = []
  reply = accepted
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    const headers = new Headers(init.headers)
    const body = init.body instanceof FormData ? init.body : JSON.parse(init.body as string)
    requests.push({ url, key: headers.get('Idempotency-Key'), workspace: headers.get('X-Workspace-Id'), body })
    return reply(body)
  }) as typeof fetch
  const native = {
    server: 'https://a.test',
    token: 't',
    captures: {
      add: async (c, content) => void rows.set(c.id, { capture: { ...c }, content }),
      list: async (server, user) => [...rows.values()].map((r) => ({ ...r.capture })).filter((c) => c.server === server && c.userId === user),
      content: async (id) => rows.get(id)!.content,
      setError: async (id, error) => void (rows.get(id)!.capture.error = error),
      remove: async (id) => void rows.delete(id),
    },
  } as NativePlatform
  setPlatform({ ...web, native })
  session.user = { id: 'U1' } as typeof session.user
  session.workspaceId = 'W1'
})
afterEach(async () => {
  // Uma passada sem pendências desarma o temporizador de nova tentativa.
  rows.clear()
  await syncCaptures()
  session.user = null
  session.workspaceId = ''
  setPlatform(web)
  globalThis.fetch = realFetch
})

test('grava no aparelho antes de enviar e só apaga depois da confirmação', async () => {
  let saved = 0
  reply = () => ((saved = rows.size), accepted())
  const results: string[] = []
  const stop = onSent((r) => results.push(r.outcome))
  await capture('access_key', 'K1')
  stop()
  expect([saved, rows.size, pending.value.length, results]).toEqual([1, 0, 0, ['created']])
})

test('sem conexão guarda, e reenvia com a mesma chave e o workspace original', async () => {
  reply = offline
  await capture('qr_code', 'Q1')
  expect([rows.size, pending.value[0]?.error]).toEqual([1, ''])
  session.workspaceId = 'W2'
  reply = accepted
  await syncCaptures()
  expect(rows.size).toBe(0)
  expect(requests.map((r) => [r.key, r.workspace])).toEqual([[requests[0]!.key, 'W1'], [requests[0]!.key, 'W1']])
  expect(requests[0]!.key).toMatch(/^[0-9A-HJKMNP-TV-Z]{26}$/)
})

test('falhas temporárias nunca descartam a captura', async () => {
  for (const status of [401, 408, 429, 500, 503]) {
    reply = () => failure(status)
    await capture('access_key', `K${status}`)
  }
  expect([...rows.values()].map((r) => r.capture.error)).toEqual(['', '', '', '', ''])
})

test('um erro do servidor em uma captura não segura as seguintes', async () => {
  reply = offline
  await capture('access_key', 'ruim')
  await capture('access_key', 'boa')
  reply = (b) => (b.value === 'ruim' ? failure(500) : accepted())
  await syncCaptures()
  expect([...rows.values()].map((r) => r.content)).toEqual(['ruim'])
})

test('recusa imediata é informada; recusa posterior fica visível até a pessoa decidir', async () => {
  reply = () => failure(422, 'INVALID_ACCESS_KEY', 'Chave inválida.')
  const e = (await capture('access_key', 'K').catch((e) => e)) as ApiError
  expect([e.message, rows.size]).toEqual(['Chave inválida.', 0])

  reply = offline
  await capture('access_key', 'K')
  reply = () => failure(422, 'INVALID_ACCESS_KEY', 'Chave inválida.')
  await syncCaptures()
  await syncCaptures()
  expect([pending.value[0]?.error, requests.length]).toEqual(['Chave inválida.', 3]) // recusada não é reenviada sozinha
  const { id } = pending.value[0]!
  await retry(id)
  expect(requests.length).toBe(4)
  await discard(id)
  expect([rows.size, pending.value.length]).toEqual([0, 0])
})

test('capturas de outra conta ou de outro servidor não são enviadas', async () => {
  reply = offline
  await capture('access_key', 'K')
  const before = requests.length
  reply = accepted
  session.user = { id: 'U2' } as typeof session.user
  await syncCaptures()
  session.user = { id: 'U1' } as typeof session.user
  platform.native!.server = 'https://b.test'
  await syncCaptures()
  expect([requests.length - before, rows.size]).toEqual([0, 1])
})

test('uma rede travada não prende a tela nem perde a captura', async () => {
  let release = () => {}
  reply = () => new Promise((r) => (release = () => r(accepted())))
  const started = Date.now()
  await capture('access_key', 'K')
  expect([Date.now() - started < 4000, pending.value.length]).toEqual([true, 1])
  reply = accepted
  release()
  await syncCaptures()
  expect([requests.length, rows.size]).toEqual([1, 0])
})

test('envios simultâneos não repetem a requisição', async () => {
  reply = offline
  await capture('access_key', 'K')
  requests = []
  reply = async () => (await Bun.sleep(10), accepted())
  await Promise.all([syncCaptures(), syncCaptures(), syncCaptures()])
  expect(requests.length).toBe(1)
})

test('XML vai como arquivo, com os bytes originais', async () => {
  reply = () => Response.json({ results: [{ fileName: 'a.xml', outcome: 'created', document: { id: 'D' } }] })
  await capture('xml', btoa('<a>\xe7</a>'), 'a.xml')
  const file = (requests[0]!.body as FormData).get('files') as File
  expect([file.name, [...new Uint8Array(await file.arrayBuffer())]]).toEqual(['a.xml', [60, 97, 62, 0xe7, 60, 47, 97, 62]])
  reply = () => Response.json({ results: [{ fileName: 'b.xml', error: { code: 'INVALID_XML', message: 'Arquivo inválido.' } }] })
  expect(((await capture('xml', 'eA==', 'b.xml').catch((e) => e)) as ApiError).message).toBe('Arquivo inválido.')
})

test('ULID é válido e segue a ordem do tempo', () => {
  expect(ulid(0)).toMatch(/^0{10}[0-9A-HJKMNP-TV-Z]{16}$/)
  expect(ulid(1469918176385).slice(0, 10)).toBe('01ARYZ6S41')
  expect(ulid(1000) < ulid(2000)).toBe(true)
})

test('endereço do servidor exige HTTPS e ignora caminhos', () => {
  expect(['notas.exemplo.com', ' https://a.test:28343/entrar ', 'http://a.test', 'ftp://a', '', 'a b'].map(serverOrigin)).toEqual([
    'https://notas.exemplo.com', 'https://a.test:28343', null, null, null, null,
  ])
})
