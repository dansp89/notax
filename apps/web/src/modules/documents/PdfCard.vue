<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import AppIcon from '../../components/AppIcon.vue'
import ModalDialog from '../../components/ModalDialog.vue'
import MoreMenu, { type MenuOption } from '../../components/MoreMenu.vue'
import TabBar from '../../components/TabBar.vue'
import { ApiError, file, type DocumentDetail } from '../../lib/api'
import { platform } from '../../lib/platform'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import PdfPages from './PdfPages.vue'
import PdfOptionsForm from './PdfOptionsForm.vue'

const props = defineProps<{ document: DocumentDetail }>()
type Layout = 'notax' | 'sefaz'
const layouts: { id: Layout; label: string }[] = [
  { id: 'sefaz', label: 'SEFAZ' },
  { id: 'notax', label: 'NotaX' },
]
const layout = ref<Layout>('sefaz')
const both = computed(() => props.document.model === '65' && props.document.items.length > 0)
const canAdjust = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const adjust = useTemplateRef('adjust')
const optionsForm = useTemplateRef('optionsForm')
function adjusted() {
  adjust.value?.close()
  void load()
}
const pdf = ref<Blob>()
const url = ref('')
const { state, run } = useAction()
/** O leitor do navegador, onde existe. No celular ele falta ou só mostra a primeira folha. */
const inline = !platform.native && navigator.pdfViewerEnabled && matchMedia('(pointer: fine)').matches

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

const name = () => `${props.document.model === '55' ? 'NFe' : 'NFCe'}-${props.document.number}${both.value && layout.value === 'sefaz' ? '-layout-SEFAZ' : ''}.pdf`
const save = () => run(() => platform.saveFile(pdf.value!, name()))

const reader = useTemplateRef('reader')
const printing = useAction()
const print = () =>
  printing.run(async () => {
    try {
      if (platform.printPdf) return await platform.printPdf(pdf.value!, name())
      try {
        if (reader.value) return reader.value.contentWindow!.print()
      } catch {
        // O leitor do Firefox não aceita o pedido: as folhas são desenhadas aqui.
      }
      await (await import('./printPages')).printPages(pdf.value!)
    } catch {
      throw new ApiError(0, 'PRINT_FAILED', 'Não foi possível imprimir. Baixe o PDF e imprima por outro aplicativo.')
    }
  })

const options = computed<MenuOption[]>(() => [
  { icon: 'download', label: 'Baixar', disabled: !url.value || state.busy, run: save },
  { icon: 'print', label: 'Imprimir', disabled: !url.value || printing.state.busy, run: print },
  ...(canAdjust.value ? [{ icon: 'settings' as const, label: 'Ajustar', run: () => adjust.value?.show() }] : []),
])
</script>

<template>
  <UiCard class="!p-3 md:!p-4">
    <div class="flex items-center gap-2">
      <TabBar v-if="both" v-model="layout" :tabs="layouts" label="Layout do PDF" sub class="mr-auto min-w-0" />
      <h2 v-else class="mr-auto px-1 font-semibold">PDF da nota</h2>
      <MoreMenu :options="options" label="Opções do PDF" class="sm:hidden" />
      <div class="hidden gap-2 sm:flex">
        <UiButton v-if="canAdjust" variant="secondary" class="!min-h-11 gap-2 !px-4" aria-haspopup="dialog" @click="adjust?.show()"><AppIcon name="settings" class="!size-5" />Ajustar</UiButton>
        <UiButton variant="secondary" class="!min-h-11 gap-2 !px-4" :busy="printing.state.busy" :disabled="!url" @click="print"><AppIcon name="print" class="!size-5" />Imprimir</UiButton>
        <UiButton class="!min-h-11 gap-2 !px-4" :busy="state.busy" :disabled="!url" @click="save"><AppIcon name="download" class="!size-5" />Baixar</UiButton>
      </div>
    </div>
    <ModalDialog v-if="canAdjust && workspace" ref="adjust" label="Ajustar o PDF" :keep="optionsForm?.changed">
      <UiCard><PdfOptionsForm ref="optionsForm" modal :workspace-id="workspace.id" @saved="adjusted" @cancel="adjust?.close()" /></UiCard>
    </ModalDialog>
    <UiAlert v-if="state.error || printing.state.error" tone="error" class="mt-3">{{ state.error || printing.state.error }}</UiAlert>
    <div v-if="!url && !state.error" class="grid gap-3 pt-3">
      <p class="px-1 text-sm text-muted">Gerando o PDF…</p>
      <LoadingShimmer kind="sheet" label="Gerando o PDF" />
    </div>
    <UiButton v-else-if="!url" variant="secondary" class="mt-3" @click="load">Tentar novamente</UiButton>
    <div v-else :id="`painel-${layout}`" role="tabpanel" :aria-labelledby="both ? `aba-${layout}` : undefined" class="mt-3">
      <!-- Sem a lista de miniaturas, a folha usa toda a largura. -->
      <iframe v-if="inline" ref="reader" :key="url" :src="`${url}#navpanes=0&view=FitH`" title="PDF da nota" class="h-[calc(100dvh-14rem)] min-h-[32rem] w-full rounded-xl border border-line bg-white" />
      <PdfPages v-else-if="pdf" :key="url" :file="pdf" />
    </div>
  </UiCard>
</template>
