<script setup lang="ts">
import { computed } from 'vue'
import { UiAlert } from '@notax/ui'
import PageIntro from '../../components/PageIntro.vue'
import { session } from '../../lib/session'
import AccountsList from './AccountsList.vue'
import MembersCard from './MembersCard.vue'

const develop = computed(() => session.user?.systemRole === 'develop')
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <template v-if="develop">
      <PageIntro text="Todas as contas da instalação. Abra uma para mudar dados, workspaces e acesso." :to="{ name: 'user-new' }" action="Cadastrar usuário" />
      <AccountsList />
    </template>
    <template v-else-if="session.workspaceId">
      <PageIntro text="Quem pode acessar o workspace em uso." />
      <MembersCard :workspace-id="session.workspaceId" />
    </template>
    <UiAlert v-else>Você ainda não participa de nenhum workspace.</UiAlert>
  </div>
</template>
