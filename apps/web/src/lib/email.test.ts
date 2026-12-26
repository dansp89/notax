import { expect, test } from 'bun:test'
import { maskEmail, validEmail } from '../../../../packages/ui/src/email'

test('e-mail: máscara e validação', () => {
  expect(maskEmail(' Ana.Souza @Exemplo.COM ')).toBe('ana.souza@exemplo.com')
  for (const ok of ['a@b.co', 'ana+notas@mail.exemplo.com.br']) expect(validEmail(ok)).toBe(true)
  for (const bad of ['', 'ana', 'ana@', '@exemplo.com', 'ana@exemplo', 'ana@exemplo.', 'ana@.com', 'ana@a..com', 'a@b@c.com', 'a b@c.com', `${'a'.repeat(250)}@b.co`]) expect(validEmail(bad)).toBe(false)
})
