/** Tempo sem leitura nem toque até a câmera fechar sozinha, e a parte dele em que ela avisa. */
export const IDLE = 120_000
export const WARN = 15_000
/** Com a chave aberta para corrigir, a pessoa pode estar comparando com o papel. */
const REVIEWING = 600_000

/** Segundos até fechar, só quando já é hora de avisar. Zero: fechar agora. */
export function closingIn(quiet: number, reviewing: boolean): number | null {
  const left = (reviewing ? REVIEWING : IDLE) - quiet
  return left > WARN ? null : Math.max(0, Math.ceil(left / 1000))
}
