import { expect, test } from 'bun:test'
import { Glob } from 'bun'

test('nenhuma tela usa alert, confirm ou prompt do navegador', async () => {
  const root = `${import.meta.dir}/..`
  const found: string[] = []
  for await (const file of new Glob('**/*.{ts,vue}').scan(root)) {
    if (/(^|[^\w.])((window|globalThis)\.)?(alert|confirm|prompt)\(/m.test(await Bun.file(`${root}/${file}`).text())) found.push(file)
  }
  expect(found).toEqual([])
})
