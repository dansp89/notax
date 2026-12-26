<script setup lang="ts">
import BrandMark from '../components/BrandMark.vue'
import ThemeToggle from '../components/ThemeToggle.vue'
</script>

<template>
  <div class="min-h-dvh">
    <header class="sticky top-0 z-10 bg-canvas/85 pt-(--safe-top) backdrop-blur-lg">
      <div class="mx-auto flex h-16 w-full max-w-3xl items-center gap-3 px-4 md:px-8">
        <BrandMark />
        <span class="flex-1 text-sm text-muted">Portal do contador</span>
        <ThemeToggle />
      </div>
    </header>
    <main class="mx-auto w-full max-w-3xl px-4 pt-4 pb-16 md:px-8">
      <RouterView class="page-enter" />
    </main>
  </div>
</template>
