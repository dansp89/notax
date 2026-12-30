/**
 * Escolhe a lente traseira. O navegador pode entregar a grande-angular ou a de
 * retratos, que em muitos celulares não têm foco automático e borram de perto.
 */
export interface Lens {
  deviceId: string
  label: string
}
const SAVED = 'notax:lens'

export const backLenses = (devices: { kind: string; deviceId: string; label: string }[]): Lens[] =>
  devices.filter((d) => d.kind === 'videoinput' && d.deviceId && /back|rear|environment|tr[aá]s/i.test(d.label)).map(({ deviceId, label }) => ({ deviceId, label }))

/** No Android, a lente principal é sempre a de número 0. Nos outros, vale a escolha do aparelho. */
export const mainLens = (lenses: Lens[]) => lenses.find((l) => /\b0, facing back/i.test(l.label))

export const savedLens = () => localStorage.getItem(SAVED) ?? ''
export const saveLens = (id: string) => (id ? localStorage.setItem(SAVED, id) : localStorage.removeItem(SAVED))

/** A maior resolução que a lente filmar. A leitura roda fora da página, então ela não trava a imagem. */
export const openLens = (deviceId?: string) =>
  navigator.mediaDevices.getUserMedia({
    video: { ...(deviceId ? { deviceId: { exact: deviceId } } : { facingMode: 'environment' }), width: { ideal: 3840 }, height: { ideal: 2160 }, frameRate: { ideal: 30 } },
  })
