<script setup lang="ts">
import { useRoute } from 'vue-router'
import UserAvatar from '../components/UserAvatar.vue'
import { session } from '../lib/session'

const route = useRoute()
</script>

<template>
  <RouterLink
    :to="{ name: 'profile' }"
    :aria-current="route.name === 'profile' ? 'page' : undefined"
    :aria-label="`Meu perfil: ${session.user?.name}`"
    :title="session.user?.name"
    class="grid size-11 shrink-0 place-items-center rounded-full transition active:scale-90 hover:bg-black/15 focus-visible:outline-2 focus-visible:outline-white"
  >
    <UserAvatar class="!size-9 !bg-surface text-sm ring-2" :class="route.name === 'profile' ? 'ring-white' : 'ring-white/40'" />
  </RouterLink>
</template>
