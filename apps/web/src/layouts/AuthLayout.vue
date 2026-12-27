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
    <footer class="pb-3 [@media(max-height:600px)]:pb-1 text-center text-xs text-muted">Powered by <span class="font-semibold text-ink">Sellvex</span></footer>
  </div>
</template>
