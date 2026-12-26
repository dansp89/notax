import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  server: {
    port: 28373,
    strictPort: true,
    // O ambiente Docker precisa estar no ar. O certificado local é autoassinado.
    proxy: { '/api': { target: process.env.NOTAX_API_URL ?? 'https://localhost:28343', secure: false, changeOrigin: false } },
  },
})
