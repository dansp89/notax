<script setup lang="ts">
import { dark, toggleTheme } from '../lib/theme'
import IconButton from './IconButton.vue'
</script>

<template>
  <IconButton :icon="dark ? 'sun' : 'moon'" :label="dark ? 'Usar tema claro' : 'Usar tema escuro'" @click="toggleTheme" />
</template>
