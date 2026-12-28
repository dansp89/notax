<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import AppIcon from '../../components/AppIcon.vue'
import TabBar from '../../components/TabBar.vue'
import { ApiError, file, type DocumentDetail } from '../../lib/api'
import { platform } from '../../lib/platform'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import PdfOptionsForm from './PdfOptionsForm.vue'

const props = defineProps<{ document: DocumentDetail }>()
type Layout = 'notax' | 'sefaz'
const layouts: { id: Layout; label: string }[] = [
  { id: 'notax', label: 'Layout NotaX' },
  { id: 'sefaz', label: 'Layout SEFAZ' },
]
const layout = ref<Layout>('notax')
const both = computed(() => props.document.model === '65' && props.document.items.length > 0)
const canAdjust = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const adjusting = ref(false)
const pdf = ref<Blob>()
const url = ref('')
const { state, run } = useAction()
/** No celular, a maioria dos navegadores não mostra PDF dentro da página. */
const inline = !platform.native && navigator.pdfViewerEnabled

const release = () => url.value && URL.revokeObjectURL(url.value)
onBeforeUnmount(release)
let latest = 0
async function load() {
  const current = ++latest
  state.error = ''
  try {
    const data = await file(`/nfce/documents/${props.document.id}/pdf?layout=${both.value ? layout.value : 'notax'}`)
    if (current !== latest) return // a pessoa já escolheu outro layout
    release()
    pdf.value = data
    url.value = URL.createObjectURL(data)
  } catch (e) {
    if (!(e instanceof ApiError)) throw e
    if (current === latest) state.error = e.message
  }
}
watch([() => props.document.version, layout], load, { immediate: true })

const save = () => run(() => platform.saveFile(pdf.value!, `${props.document.model === '55' ? 'NFe' : 'NFCe'}-${props.document.number}${both.value && layout.value === 'sefaz' ? '-layout-SEFAZ' : ''}.pdf`))
</script>

<template>
  <UiCard class="!p-3 md:!p-4">
    <div class="flex flex-wrap items-center gap-2">
      <TabBar v-if="both" v-model="layout" :tabs="layouts" label="Layout do PDF" sub class="mr-auto" />
      <h2 v-else class="mr-auto px-1 font-semibold">PDF da nota</h2>
      <UiButton v-if="canAdjust" variant="secondary" class="!min-h-11 gap-2 !px-4" :aria-expanded="adjusting" aria-controls="ajustes-pdf" @click="adjusting = !adjusting">
        <AppIcon name="settings" class="!size-5" />Ajustar
      </UiButton>
      <UiButton class="!min-h-11 gap-2 !px-4" :busy="state.busy" :disabled="!url" @click="save"><AppIcon name="download" class="!size-5" />Baixar PDF</UiButton>
    </div>
    <div v-if="adjusting && workspace" id="ajustes-pdf" class="mt-3 rounded-xl border border-line p-4">
      <PdfOptionsForm :workspace-id="workspace.id" @saved="load" />
    </div>
    <UiAlert v-if="state.error" tone="error" class="mt-3">{{ state.error }}</UiAlert>
    <div v-if="!url && !state.error" class="grid gap-3 pt-3">
      <p class="px-1 text-sm text-muted">Gerando o PDF…</p>
      <LoadingShimmer kind="sheet" label="Gerando o PDF" />
    </div>
    <UiButton v-else-if="!url" variant="secondary" class="mt-3" @click="load">Tentar novamente</UiButton>
    <div v-else :id="`painel-${layout}`" role="tabpanel" :aria-labelledby="both ? `aba-${layout}` : undefined" class="mt-3">
      <!-- Sem a lista de miniaturas, a folha usa toda a largura. -->
      <iframe v-if="inline" :key="url" :src="`${url}#navpanes=0&view=FitH`" title="PDF da nota" class="h-[calc(100dvh-14rem)] min-h-[32rem] w-full rounded-xl border border-line bg-white" />
      <p v-else class="px-1 text-sm text-muted">Este aparelho não mostra PDF dentro da página. Baixe para abrir.</p>
    </div>
  </UiCard>
</template>
