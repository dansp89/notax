<script setup lang="ts">
import { computed } from 'vue'
import type { Place } from './frame'

/** Quadro que procura e vai até o código. Sem `place`, ele descansa no centro. */
const props = defineProps<{ wide: boolean; place?: Place; done: boolean }>()
const style = computed(() => {
  const p = props.place
  return p && { left: `${p.x}px`, top: `${p.y}px`, width: `${p.width}px`, height: `${p.height}px`, transform: `translate(-50%, -50%) rotate(${p.turn}deg)` }
})
</script>

<template>
  <div class="viewfinder" :class="{ 'viewfinder-wide': wide, 'viewfinder-found': place, 'viewfinder-done': done }" :style="style" aria-hidden="true">
    <i /><i /><i /><i />
    <span v-if="!place && !done" class="viewfinder-scan" />
  </div>
</template>
