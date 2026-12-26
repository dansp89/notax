import { setPlatform } from '../../web/src/lib/platform'
import { createNativePlatform } from './native'

try {
  setPlatform(await createNativePlatform())
  await import('../../web/src/main') // só depois: as telas já encontram o aparelho pronto
  const [{ applyTheme }, { startCaptureSync }] = await Promise.all([import('../../web/src/lib/theme'), import('../../web/src/lib/captures')])
  applyTheme()
  startCaptureSync()
} catch (e) {
  console.error(e)
  document.body.textContent = 'Não foi possível abrir o NotaX. Feche o aplicativo e abra de novo. Suas capturas continuam guardadas.'
}
