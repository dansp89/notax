<script setup lang="ts">
import BrandName from '../components/BrandName.vue'
import NoteMark from '../components/NoteMark.vue'
import ThemeToggle from '../components/ThemeToggle.vue'
</script>

<template>
  <div class="min-h-dvh pt-(--safe-top) pb-(--safe-bottom)">
    <div class="flex justify-end p-2"><ThemeToggle /></div>
    <main class="mx-auto grid w-full max-w-sm gap-8 px-5 pt-4 pb-10 sm:pt-12">
      <header class="grid justify-items-center gap-3 text-center">
        <span class="grid size-20 place-items-center rounded-3xl bg-surface shadow-card"><NoteMark class="size-12" /></span>
        <div>
          <p class="text-2xl"><BrandName /></p>
          <p class="text-sm text-muted">Suas notas. Sua organização. Seu controle.</p>
        </div>
      </header>
      <RouterView class="page-enter" />
    </main>
  </div>
</template>
