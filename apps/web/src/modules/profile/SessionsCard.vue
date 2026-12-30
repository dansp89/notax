<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiCard } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import SelectBar from '../../components/SelectBar.vue'
import { api, type Session } from '../../lib/api'
import { deviceName } from '../../lib/device'
import { formatDateTime } from '../../lib/labels'
import { all, live } from '../../lib/live'
import { onShown } from '../../lib/onShown'
import { confirmEach, useSelection } from '../../lib/selection'
import { useAction } from '../../lib/useAction'

const sessions = ref<Session[]>([])
const { state, run } = useAction()
const load = () => live(all<Session>('/auth/sessions'), (list) => void (sessions.value = list))
onShown(() => run(load))
const selection = useSelection(() => sessions.value.filter((s) => !s.current).map((s) => s.id))
async function revoke(ids: string[]) {
  const question = { title: ids.length === 1 ? 'Encerrar esta sessão?' : `Encerrar ${ids.length} sessões?`, text: 'Para voltar a entrar no aparelho, será preciso informar o e-mail e a senha.', confirm: 'Encerrar', danger: true }
  if (await confirmEach(question, ids, (id) => api('DELETE', `/auth/sessions/${id}`))) selection.stop()
  await run(load)
}
</script>

<template>
  <UiCard title="Sessões ativas">
    <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!sessions.length && !state.error" kind="lines" :count="3" />
    <SelectBar v-if="sessions.length > 2" v-slot="{ empty }" :selection="selection" :summary="`${sessions.length} sessões`" all-label="Todas, menos esta" card>
      <IconButton icon="exit" label="Encerrar as selecionadas" tone="danger" :disabled="empty || state.busy" @click="revoke(selection.chosen.value)" />
    </SelectBar>
    <ul class="divide-y divide-line">
      <li v-for="s in sessions" :key="s.id">
        <component :is="selection.on.value && !s.current ? 'label' : 'div'" class="flex items-center gap-3 py-3">
          <input v-if="selection.on.value" type="checkbox" class="size-5 shrink-0 accent-brand" :disabled="s.current" :checked="!s.current && selection.has(s.id)" @change="selection.toggle(s.id)" />
          <div class="min-w-0 flex-1">
            <p class="text-sm font-medium" :title="s.userAgent">{{ deviceName(s.userAgent, s.clientType === 'mobile') }}</p>
            <p class="text-sm text-muted">{{ s.ip }} · último uso em {{ formatDateTime(s.lastSeenAt) }}</p>
          </div>
          <span v-if="s.current" class="shrink-0 text-sm font-medium text-brand">Esta sessão</span>
          <IconButton v-else-if="!selection.on.value" icon="exit" label="Encerrar" tone="danger" class="-mr-2" :disabled="state.busy" @click="revoke([s.id])" />
        </component>
      </li>
    </ul>
  </UiCard>
</template>
