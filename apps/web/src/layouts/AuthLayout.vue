<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import BrandMark from '../components/BrandMark.vue'
import BrandName from '../components/BrandName.vue'
import NoteMark from '../components/NoteMark.vue'
import ThemeToggle from '../components/ThemeToggle.vue'

const route = useRoute()
/** Formulários maiores usam a marca em uma linha, para caber na janela sem rolagem. */
const compact = computed(() => ['register', 'setup', 'invite'].includes(String(route.name)))
</script>

<template>
  <div class="relative flex min-h-dvh pt-(--safe-top) pb-(--safe-bottom)">
    <ThemeToggle class="absolute! top-[calc(0.5rem+var(--safe-top))] right-2" />
    <main class="m-auto grid w-full max-w-sm px-5 py-4" :class="compact ? 'gap-4' : 'gap-7'">
      <BrandMark v-if="compact" class="justify-self-center" />
      <header v-else class="grid justify-items-center gap-2 text-center">
        <NoteMark class="size-16" />
        <div>
          <p class="text-2xl"><BrandName /></p>
          <p class="text-sm text-muted">Suas notas. Sua organização. Seu controle.</p>
        </div>
      </header>
      <RouterView class="page-enter" />
    </main>
  </div>
</template>
