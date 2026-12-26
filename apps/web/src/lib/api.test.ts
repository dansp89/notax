import { afterEach, expect, mock, test } from 'bun:test'
import { api, ApiError, listAll, setUnauthenticatedHandler } from './api'

const realFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = realFetch
})

function respond(...responses: Response[]) {
  const fn = mock(async (_url: string) => responses.shift()!)
  globalThis.fetch = fn as unknown as typeof fetch
  return fn
}

const failure = async (p: Promise<unknown>) => (await p.catch((e) => e)) as ApiError

test('percorre todas as páginas', async () => {
  const fn = respond(Response.json({ items: [1, 2], nextCursor: 'C' }), Response.json({ items: [3], nextCursor: null }))
  expect(await listAll<number>('/x')).toEqual([1, 2, 3])
  expect(fn.mock.calls.map((c) => c[0])).toEqual(['/api/v1/x?limit=100', '/api/v1/x?limit=100&cursor=C'])
})

test('expõe os campos inválidos', async () => {
  respond(Response.json({ error: { code: 'VALIDATION_FAILED', message: 'm', fields: { email: 'inválido' } } }, { status: 400 }))
  const e = await failure(api('POST', '/x', {}))
  expect([e.status, e.code, e.fields.email]).toEqual([400, 'VALIDATION_FAILED', 'inválido'])
})

test('só avisa sobre sessão encerrada quando o código é UNAUTHENTICATED', async () => {
  const handler = mock(() => {})
  setUnauthenticatedHandler(handler)
  respond(
    Response.json({ error: { code: 'INVALID_CREDENTIALS', message: 'm' } }, { status: 401 }),
    Response.json({ error: { code: 'UNAUTHENTICATED', message: 'm' } }, { status: 401 }),
  )
  await failure(api('POST', '/auth/login', {}))
  expect(handler).toHaveBeenCalledTimes(0)
  await failure(api('GET', '/auth/me'))
  expect(handler).toHaveBeenCalledTimes(1)
})

test('trata resposta que não é JSON e corpo vazio', async () => {
  respond(new Response('<html>', { status: 502 }), new Response(null, { status: 204 }))
  expect((await failure(api('GET', '/x'))).status).toBe(502)
  expect(await api('POST', '/x')).toBeUndefined()
})
