<script setup lang="ts">
import PlatformSettingsCard from './PlatformSettingsCard.vue'
import UsersCard from './UsersCard.vue'
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <RouterLink :to="{ name: 'settings' }" class="justify-self-start py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Voltar para configurações</RouterLink>
    <h1 class="text-2xl font-bold">Instalação</h1>
    <UsersCard />
    <PlatformSettingsCard />
  </div>
</template>
