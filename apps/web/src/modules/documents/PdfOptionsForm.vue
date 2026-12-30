<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type PdfOptions } from '../../lib/api'
import { onShown } from '../../lib/onShown'
import { saveAll, useSave } from '../../lib/saving'
import { once, one } from '../../lib/live'
import { useAction } from '../../lib/useAction'

const props = defineProps<{
  workspaceId: string
  /** Em uma janela, a barra de salvar da tela fica por baixo: o formulário traz os próprios botões. */
  modal?: boolean
}>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const scope = { workspaceId: props.workspaceId }
type Field = PdfOptions['sideFields'][number]
const fields: { id: Field; label: string }[] = [
  { id: 'workspace', label: 'Workspace' },
  { id: 'note', label: 'Número e série' },
  { id: 'issuer', label: 'Loja' },
  { id: 'taxId', label: 'CNPJ da loja' },
  { id: 'date', label: 'Data' },
  { id: 'total', label: 'Valor' },
  { id: 'accessKey', label: 'Chave de acesso' },
  { id: 'sheet', label: 'Folha 1 de 2' },
]
const form = reactive<PdfOptions>({ footer: true, footerText: '', side: true, sideFields: [] })
const current = ref('')
let before: PdfOptions
const { state, run } = useAction()
/** A ordem em que a pessoa marca não importa. */
const text = (o: PdfOptions) => JSON.stringify([o.footer, o.footerText.trim(), o.side, [...o.sideFields].sort()])
const changed = computed(() => !!current.value && text(form) !== current.value)

function show(o: PdfOptions) {
  before = { ...o, sideFields: [...o.sideFields] }
  Object.assign(form, o)
  current.value = text(o)
}
onShown(() => {
  if (!changed.value) void run(async () => show(await once(one<PdfOptions>('/accounting/pdf-options', scope))))
})
const save = () =>
  run(async () => {
    show(await api<PdfOptions>('PUT', '/accounting/pdf-options', form, scope))
    emit('saved')
  })
defineExpose({ changed })
useSave({ dirty: () => changed.value, save, discard: () => show(before) })
</script>

<template>
  <LoadingShimmer v-if="!current && !state.error" kind="form" />
  <form v-else class="grid gap-x-8 gap-y-4" :class="!modal && 'lg:grid-cols-2'" novalidate @submit.prevent="modal ? save() : saveAll()">
    <fieldset class="grid content-start gap-2">
      <label class="flex min-h-11 cursor-pointer items-center gap-3 font-medium">
        <input v-model="form.footer" type="checkbox" class="size-5 shrink-0 accent-brand" />
        Texto no rodapé
      </label>
      <UiInput v-if="form.footer" v-model="form.footerText" label="Seu texto" maxlength="160" autocomplete="off" hint="Em branco, usa o aviso padrão de que é uma cópia e não substitui o documento fiscal." :error="state.fields.footerText" />
    </fieldset>
    <fieldset class="grid content-start gap-2">
      <label class="flex min-h-11 cursor-pointer items-center gap-3 font-medium">
        <input v-model="form.side" type="checkbox" class="size-5 shrink-0 accent-brand" />
        Identificar cada folha na lateral
      </label>
      <template v-if="form.side">
        <p class="text-sm text-muted">Se as folhas impressas se separarem, dá para saber de qual cupom é cada uma.</p>
        <div class="flex flex-wrap gap-2">
          <label
            v-for="f in fields"
            :key="f.id"
            class="flex min-h-11 cursor-pointer items-center gap-2 rounded-xl border border-line px-3 text-sm transition has-checked:border-brand has-checked:bg-brand/10 has-focus-visible:outline-2 has-focus-visible:outline-brand"
          >
            <input v-model="form.sideFields" type="checkbox" :value="f.id" class="size-4 accent-brand" />
            {{ f.label }}
          </label>
        </div>
        <p v-if="state.fields.sideFields" role="alert" class="text-sm text-danger">{{ state.fields.sideFields }}</p>
      </template>
    </fieldset>
    <p class="text-sm text-muted" :class="!modal && 'lg:col-span-2'">Vale para os dois layouts, na tela e nos próximos ZIP do mês.</p>
    <UiAlert v-if="state.error" tone="error" :class="!modal && 'lg:col-span-2'">{{ state.error }}</UiAlert>
    <div v-if="modal" class="sticky bottom-0 -mx-5 -mb-5 flex gap-2 rounded-b-2xl bg-surface px-5 pt-2 pb-4 *:flex-1">
      <UiButton variant="secondary" :disabled="state.busy" @click="emit('cancel')">Cancelar</UiButton>
      <UiButton type="submit" :busy="state.busy" :disabled="!changed">Salvar</UiButton>
    </div>
    <button v-else type="submit" class="hidden" tabindex="-1">Salvar</button>
  </form>
</template>
