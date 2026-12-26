<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import PanelCards, { pick, type Panel } from './PanelCards.vue'
import TabBar from './TabBar.vue'

/** Abas ligadas ao endereço: dá para recarregar, voltar e guardar o link. */
const props = defineProps<{ panels: Panel[]; tab?: string; label: string; route: string; params?: Record<string, string> }>()
const router = useRouter()
const panel = computed(() => pick(props.panels, props.tab))
const active = computed({ get: () => panel.value.id, set: (tab) => void router.push({ name: props.route, params: { ...props.params, tab } }) })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <TabBar v-if="panels.length > 1" v-model="active" :tabs="panels" :label="label" />
    <!-- Os painéis abertos continuam montados: trocar de aba não perde o que foi digitado. -->
    <KeepAlive>
      <PanelCards :id="`painel-${active}`" :key="active" role="tabpanel" :aria-labelledby="`aba-${active}`" :cards="panel.cards" />
    </KeepAlive>
  </div>
</template>
