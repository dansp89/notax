<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import BrandName from '../components/BrandName.vue'
import NoteMark from '../components/NoteMark.vue'
import ThemeToggle from '../components/ThemeToggle.vue'

const route = useRoute()
/** A marca é igual em todas as telas. Formulários maiores só têm menos espaço em volta, para caber sem rolagem. */
const compact = computed(() => ['register', 'setup', 'invite'].includes(String(route.name)))
</script>

<template>
  <div class="relative flex min-h-dvh flex-col pt-(--safe-top) pb-(--safe-bottom)">
    <ThemeToggle class="absolute! top-[calc(0.5rem+var(--safe-top))] right-2" />
    <main class="m-auto grid w-full max-w-sm px-5 py-4 [@media(max-height:600px)]:py-1" :class="compact ? 'gap-4' : 'gap-7'">
      <header class="grid justify-items-center gap-1 text-center">
        <p class="flex items-center gap-3 text-3xl"><NoteMark class="size-13" /><BrandName /></p>
        <p class="text-sm text-muted [@media(max-height:600px)]:hidden">Suas notas. Sua organização. Seu controle.</p>
      </header>
      <RouterView class="page-enter" />
    </main>
    <footer class="flex items-center justify-center gap-3 pb-3 text-xs text-muted [@media(max-height:600px)]:pb-1">
      <p>Powered by <a href="https://github.com/dansp89" target="_blank" rel="noopener" class="-my-1 inline-block py-1 font-semibold text-ink hover:text-brand hover:underline">DanSP.DEV</a></p>
      <a href="https://github.com/dansp89/notax" target="_blank" rel="noopener" aria-label="Código aberto no GitHub" title="Código aberto no GitHub" class="-m-1 p-1 text-ink hover:text-brand">
        <svg viewBox="0 0 16 16" class="size-4" fill="currentColor" aria-hidden="true"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/></svg>
      </a>
    </footer>
  </div>
</template>
