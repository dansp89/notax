<script setup lang="ts">
import '../lib/menu' // a largura escolhida já vale na abertura
import LoadingShimmer from '../components/LoadingShimmer.vue'
</script>

<template>
  <div class="min-h-dvh md:pl-(--menu)">
    <div class="menu-panel fixed inset-y-0 left-0 hidden w-(--menu) md:block" />
    <div class="mx-auto grid max-w-4xl grid-cols-1 gap-5 px-4 pt-[calc(5rem+var(--safe-top))] md:px-8">
      <LoadingShimmer />
      <LoadingShimmer kind="rows" :count="5" />
    </div>
  </div>
</template>
