<script setup lang="ts">
import { avatar, initials } from '../lib/avatar'
import { session } from '../lib/session'
</script>

<template>
  <!-- O nome sempre acompanha, à vista ou no rótulo do link: a imagem é decorativa. -->
  <span aria-hidden="true" class="grid size-11 shrink-0 place-items-center overflow-hidden rounded-full bg-brand/12 font-semibold text-brand select-none">
    <img v-if="avatar" :src="avatar" alt="" class="size-full object-cover" />
    <template v-else>{{ initials(session.user?.name ?? '') }}</template>
  </span>
</template>
