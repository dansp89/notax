<script setup lang="ts">
import { computed, ref } from 'vue'
import PageIntro from '../../components/PageIntro.vue'
import type { AccountingPackage } from '../../lib/api'
import { workspace } from '../../lib/session'
import PackagesCard from './PackagesCard.vue'
import SharesCard from './SharesCard.vue'

const canShare = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const sharing = ref<AccountingPackage>()
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <PageIntro text="Os pacotes gerados ao fechar cada mês e quem recebeu acesso a eles." />
    <SharesCard v-if="canShare" :package="sharing" @done="sharing = undefined" />
    <PackagesCard :can-share="canShare" @share="sharing = $event" />
  </div>
</template>
