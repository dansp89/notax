<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import PanelCards, { pick, type Panel } from './PanelCards.vue'
import TabBar from './TabBar.vue'

/** Abas e subabas ligadas ao endereço: dá para recarregar, voltar e guardar o link. */
const props = defineProps<{ panels: Panel[]; tab?: string; sub?: string; label: string; route: string; params?: Record<string, string> }>()
const router = useRouter()
const panel = computed(() => pick(props.panels, props.tab))
const child = computed(() => (panel.value.panels ? pick(panel.value.panels, props.sub) : undefined))
const shown = computed(() => child.value ?? panel.value)
const go = (tab: string, sub?: string) => void router.push({ name: props.route, params: { ...props.params, tab, sub } })
const active = computed({ get: () => panel.value.id, set: (tab) => go(tab) })
const activeSub = computed({ get: () => child.value?.id ?? '', set: (sub) => go(panel.value.id, sub) })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <TabBar v-if="panels.length > 1" v-model="active" :tabs="panels" :label="label" />
    <TabBar v-if="panel.panels" :key="panel.id" v-model="activeSub" :tabs="panel.panels" :label="panel.label" sub />
    <!-- Os painéis abertos continuam montados: trocar de aba não perde o que foi digitado. -->
    <KeepAlive>
      <PanelCards :id="`painel-${shown.id}`" :key="`${panel.id}/${shown.id}`" role="tabpanel" :aria-labelledby="`aba-${shown.id}`" :cards="shown.cards" />
    </KeepAlive>
  </div>
</template>
