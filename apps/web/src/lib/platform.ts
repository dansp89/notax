/** Captura guardada no aparelho até o servidor confirmar o recebimento. */
export interface PendingCapture {
  /** ULID criado no aparelho. Também é a chave de idempotência do envio. */
  id: string
  server: string
  userId: string
  workspaceId: string
  type: 'qr_code' | 'access_key' | 'xml'
  /** Nome do arquivo, no caso de XML. */
  name: string
  createdAt: string
  /** Motivo da recusa. Vazio enquanto aguarda o envio. */
  error: string
}

export interface CaptureStore {
  /** Só retorna depois de gravar no aparelho. O conteúdo de XML vai em base64. */
  add(capture: PendingCapture, content: string): Promise<void>
  list(server: string, userId: string): Promise<PendingCapture[]>
  content(id: string): Promise<string>
  setError(id: string, error: string): Promise<void>
  remove(id: string): Promise<void>
}

/** O que muda entre o navegador e o aplicativo instalado. */
export interface Platform {
  native?: NativePlatform
  themeChanged?(dark: boolean, background: string): void
  saveFile(file: Blob, name: string): Promise<void>
  /** Imprime um PDF. Ausente no navegador, que imprime por conta própria. */
  printPdf?(file: Blob, name: string): Promise<void>
}

export interface NativePlatform {
  /** Endereço do servidor escolhido, sem barra no fim. */
  server: string
  setServer(url: string): Promise<void>
  token: string
  setToken(token: string): Promise<void>
  /** Últimos dados da conta, para abrir o aplicativo sem conexão. */
  profile(): Promise<string | null>
  setProfile(json: string | null): Promise<void>
  /** Abre o leitor do aparelho. Nulo quando a pessoa desiste. */
  scan(): Promise<string | null>
  /** Apaga as fotos que a câmera do aparelho deixou na pasta do aplicativo. */
  forgetPhotos(): Promise<void>
  captures: CaptureStore
  /** Avisa quando o aplicativo volta para a frente ou a conexão retorna. */
  onWake(handler: () => void): void
}

export let platform: Platform = {
  async saveFile(file, name) {
    const url = URL.createObjectURL(file)
    const link = document.createElement('a')
    link.href = url
    link.download = name
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 10_000)
  },
}

export function setPlatform(value: Platform) {
  platform = value
}
