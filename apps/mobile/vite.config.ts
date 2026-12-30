import { readFileSync } from 'node:fs'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, type Plugin } from 'vite'

/** Aproveita os arquivos públicos do web, menos a documentação da API. */
const sharedFiles = (names: string[]): Plugin => ({
  name: 'notax-shared-files',
  generateBundle() {
    for (const fileName of names) {
      this.emitFile({ type: 'asset', fileName, source: readFileSync(new URL(`../web/public/${fileName}`, import.meta.url)) })
    }
  },
})

export default defineConfig({
  plugins: [vue(), tailwindcss(), sharedFiles(['theme.js', 'boot.css', 'favicon.svg'])],
  publicDir: '../web/public',
  build: {
    target: 'es2023',
    emptyOutDir: true,
    copyPublicDir: false,
    // O Android descompacta e renomeia arquivos .gz ao montar o pacote: o idioma do leitor de texto leva outra extensão.
    rolldownOptions: { output: { assetFileNames: ({ names }) => (names[0]?.endsWith('.gz') ? 'assets/[name]-[hash].bin' : 'assets/[name]-[hash][extname]') } },
  },
})
