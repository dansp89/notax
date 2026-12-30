import { KeychainAccess, SecureStorage } from '@aparajita/capacitor-secure-storage'
import { App } from '@capacitor/app'
import type { CapacitorBarcodeScannerPlugin } from '@capacitor/barcode-scanner'
import { Capacitor, registerPlugin, SystemBars, SystemBarsStyle } from '@capacitor/core'
import { Directory, Filesystem } from '@capacitor/filesystem'
import { Network } from '@capacitor/network'
import { Share } from '@capacitor/share'
import { toBase64 } from '../../web/src/lib/base64'
import type { Platform } from '../../web/src/lib/platform'
import { captureStore, openDatabase, preferences } from './database'

// Só a parte nativa: o pacote traria junto um leitor para navegadores, grande e sem uso aqui.
const BarcodeScanner = registerPlugin<CapacitorBarcodeScannerPlugin>('CapacitorBarcodeScanner')
// Complemento próprio, só no Android: WindowThemePlugin.java.
const WindowTheme = registerPlugin<{ setBackground(options: { color: string }): Promise<void> }>('WindowTheme')
// Também próprio e só no Android: PdfPrintPlugin.java.
const PdfPrint = registerPlugin<{ print(options: { uri: string; name: string }): Promise<void> }>('PdfPrint')
const QR_CODE = 0
const BACK_CAMERA = 1
const ADAPTIVE = 3

const TOKEN = 'session-token'
const DOWNLOADS = 'downloads'
const PIECE = 1_500_000 // múltiplo de 3: os pedaços em base64 se juntam sem sobras

export async function createNativePlatform(): Promise<Platform> {
  const db = await openDatabase()
  const prefs = preferences(db)
  await SecureStorage.setDefaultKeychainAccess(KeychainAccess.whenUnlockedThisDeviceOnly)
  closeWithBackButton()
  void forgetPhotos() // se o aplicativo fechou no meio de uma leitura

  const native = {
    server: (await prefs.get('server')) ?? import.meta.env.VITE_NOTAX_SERVER ?? '',
    async setServer(url: string) {
      await prefs.set('server', url)
      native.server = url
    },
    // Uma chave perdida pelo sistema só exige entrar de novo.
    token: String((await SecureStorage.get(TOKEN).catch(() => null)) ?? ''),
    async setToken(token: string) {
      native.token = token
      if (token) await SecureStorage.set(TOKEN, token)
      else await SecureStorage.remove(TOKEN)
    },
    profile: () => prefs.get('profile'),
    setProfile: (json: string | null) => prefs.set('profile', json),
    scan,
    forgetPhotos,
    captures: captureStore(db),
    onWake(handler: () => void) {
      void App.addListener('resume', handler)
      void Network.addListener('networkStatusChange', (s) => s.connected && handler())
    },
  }
  return {
    native,
    themeChanged(dark, background) {
      void SystemBars.setStyle({ style: dark ? SystemBarsStyle.Dark : SystemBarsStyle.Light })
      if (Capacitor.getPlatform() === 'android') void WindowTheme.setBackground({ color: background })
    },
    saveFile,
    printPdf,
  }
}

async function scan(): Promise<string | null> {
  try {
    const { ScanResult } = await BarcodeScanner.scanBarcode({
      hint: QR_CODE,
      cameraDirection: BACK_CAMERA,
      scanOrientation: ADAPTIVE,
      scanButton: false,
      scanText: ' ',
      scanInstructions: 'Enquadre o QR Code impresso na nota.',
      cancelButtonAccessibilityLabel: 'Fechar câmera',
      torchButtonOnAccessibilityLabel: 'Acender lanterna',
      torchButtonOffAccessibilityLabel: 'Apagar lanterna',
      vibrateOnScan: true,
    })
    return ScanResult || null
  } catch (e) {
    if ((e as { code?: string }).code === 'OS-PLUG-BARC-0006') return null // a pessoa fechou a câmera
    throw e
  }
}

/** O Android guarda cada foto tirada nesta pasta, que é só do aplicativo. O iOS cuida das dele. */
async function forgetPhotos() {
  if (Capacitor.getPlatform() !== 'android') return
  await Filesystem.rmdir({ path: 'Pictures', directory: Directory.External, recursive: true }).catch(() => {}) // nada a apagar
}

/** Deixa o arquivo na pasta do aplicativo e devolve o endereço dele. */
async function store(file: Blob, name: string) {
  // Notas são dados privados: a cópia anterior não fica acumulada no aparelho.
  await Filesystem.rmdir({ path: DOWNLOADS, directory: Directory.Cache, recursive: true }).catch(() => {})
  const target = { path: `${DOWNLOADS}/${name.replace(/[^\p{L}\p{N}._ -]/gu, '_')}`, directory: Directory.Cache }
  const { uri } = await Filesystem.writeFile({ ...target, data: await toBase64(file.slice(0, PIECE)), recursive: true })
  for (let i = PIECE; i < file.size; i += PIECE) await Filesystem.appendFile({ ...target, data: await toBase64(file.slice(i, i + PIECE)) })
  return uri
}

/** Entrega o arquivo ao sistema, que oferece salvar ou enviar a outro aplicativo. */
async function saveFile(file: Blob, name: string) {
  const uri = await store(file, name)
  await Share.share({ files: [uri] }).catch((e: Error) => {
    if (!/cancel/i.test(e.message)) throw e
  })
}

/** No iOS, Imprimir é uma das opções do menu de compartilhar. */
async function printPdf(file: Blob, name: string) {
  if (Capacitor.getPlatform() !== 'android') return saveFile(file, name)
  await PdfPrint.print({ uri: await store(file, name), name })
}

function closeWithBackButton() {
  void App.addListener('backButton', ({ canGoBack }) => {
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')
    if (dialog) dialog.close()
    else if (canGoBack) history.back()
    else void App.minimizeApp()
  })
}
