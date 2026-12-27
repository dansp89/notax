import type { CapacitorConfig } from '@capacitor/cli'

export default {
  appId: 'br.notax.app',
  appName: 'NotaX',
  webDir: 'dist',
  // Origem própria, em domínio reservado: é ela que a API autoriza.
  server: { hostname: 'app.notax.localhost', androidScheme: 'https', iosScheme: 'capacitor' },
  // O registro do Capacitor imprime tudo o que passa pelos plugins, inclusive notas e token.
  loggingBehavior: 'none',
  plugins: {
    // As telas ocupam a tela toda e reservam o espaço das barras por conta própria.
    SystemBars: { insetsHandling: 'css', initialViewportFitValueHint: 'cover' },
    // As notas guardadas no aparelho não vão para o backup do iCloud.
    CapacitorSQLite: { androidIsEncryption: false, iosIsEncryption: false, iosDatabaseLocation: 'Library/CapacitorDatabase', iosExcludeFromBackup: true },
  },
} satisfies CapacitorConfig
