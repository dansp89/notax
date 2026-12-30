<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput, UiTextarea } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import StatusPill from '../../components/StatusPill.vue'
import TabBar from '../../components/TabBar.vue'
import { api, type EmailTemplate } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { saveAll, useSave } from '../../lib/saving'
import { session } from '../../lib/session'
import { once, one } from '../../lib/live'
import { useAction } from '../../lib/useAction'
import EmailPreview from './EmailPreview.vue'

type Content = { subject: string; body: string }
const items = ref<EmailTemplate[]>([])
/** Um rascunho por modelo: trocar de modelo não perde o que foi digitado. */
const drafts = reactive<Record<string, Content>>({})
const key = ref('')
const current = computed(() => items.value.find((t) => t.key === key.value))
const draft = computed(() => drafts[key.value])
const options = computed(() => items.value.map((t) => ({ value: t.key, label: `${t.label}${dirty(t) ? ' (alterado)' : ''}` })))
const { state, run } = useAction()

const same = (a: Content, b: Content) => a.subject.trim() === b.subject.trim() && a.body.trim() === b.body.trim()
const dirty = (t: EmailTemplate) => !!drafts[t.key] && !same(drafts[t.key]!, t)
const reset = (t: EmailTemplate) => (drafts[t.key] = { subject: t.subject, body: t.body })
onMounted(() =>
  run(async () => {
    items.value = (await once(one<{ items: EmailTemplate[] }>('/platform/email/templates'))).items
    items.value.forEach(reset)
    key.value = items.value[0]!.key
  }),
)

async function save() {
  done.value = ''
  for (const { key: k } of items.value.filter(dirty)) {
    const ok = await run(async () => {
      items.value = (await api<{ items: EmailTemplate[] }>('PUT', `/platform/email/templates/${k}`, drafts[k])).items
      reset(items.value.find((t) => t.key === k)!)
    })
    if (!ok) {
      key.value = k // mostra o modelo que não foi aceito
      return false
    }
  }
  return true
}
useSave({ dirty: () => items.value.some(dirty), save, discard: () => items.value.filter(dirty).forEach(reset) })
const restore = () =>
  confirmAction({ title: 'Usar o texto padrão?', text: 'O texto que está na tela é trocado. Só vale depois de salvar.', confirm: 'Trocar' }, async () => void (drafts[key.value] = { ...current.value!.default }))

const editor = useTemplateRef<HTMLElement>('editor')
const token = (name: string) => `{${name}}`
async function insert(name: string) {
  const area = editor.value!.querySelector('textarea')!
  const [start, end] = [area.selectionStart, area.selectionEnd]
  const text = token(name)
  drafts[key.value]!.body = area.value.slice(0, start) + text + area.value.slice(end)
  await nextTick()
  area.focus()
  area.setSelectionRange(start + text.length, start + text.length)
}

const preview = ref<{ subject: string; html: string }>()
let timer: ReturnType<typeof setTimeout> | undefined
let latest = 0
watch(
  [key, () => draft.value?.subject, () => draft.value?.body],
  ([k], [before]) => {
    clearTimeout(timer)
    if (!draft.value) return
    timer = setTimeout(async () => {
      const request = ++latest
      try {
        const next = await api<{ subject: string; html: string }>('POST', `/platform/email/templates/${k}/preview`, draft.value)
        if (request === latest) preview.value = next
      } catch {
        // Sem conexão, a última prévia continua; salvar mostra o motivo.
      }
    }, k === before ? 300 : 0)
  },
)
onBeforeUnmount(() => clearTimeout(timer))

const views = [
  { id: 'texto', label: 'Texto' },
  { id: 'previa', label: 'Prévia' },
]
const view = ref('texto')

const to = ref(session.user?.email ?? '')
const done = ref('')
const test = () => {
  done.value = ''
  return run(async () => {
    await api('POST', '/platform/email/test-message', { to: to.value, template: { key: key.value, ...draft.value } })
    done.value = `Mensagem entregue ao servidor. Confira a caixa de entrada de ${to.value}.`
  })
}
watch(key, () => (done.value = ''))
</script>

<template>
  <UiCard>
    <div class="flex flex-wrap items-end gap-3">
      <UiCombobox v-model="key" label="Modelo" :options="options" class="min-w-0 flex-1 basis-60" />
      <StatusPill v-if="current" :tone="current.updatedAt ? 'brand' : 'neutral'" class="mb-3.5">{{ current.updatedAt ? 'Personalizado' : 'Texto padrão' }}</StatusPill>
    </div>
    <UiAlert v-if="state.error" tone="error" class="mt-4">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!current && !state.error" kind="form" class="mt-4" />
    <template v-if="current && draft">
      <p class="mt-2 text-sm text-muted">{{ current.when }}</p>
      <!-- Em telas largas, os dois lados aparecem juntos. -->
      <TabBar v-model="view" :tabs="views" label="Edição do modelo" sub class="mt-4 lg:hidden" />
      <div class="mt-4 grid grid-cols-1 items-start gap-6 lg:grid-cols-2">
        <form id="painel-texto" class="gap-4 lg:grid" :class="view === 'texto' ? 'grid' : 'hidden'" novalidate @submit.prevent="saveAll">
          <UiInput v-model="draft.subject" label="Assunto" maxlength="150" autocomplete="off" :error="state.fields.subject" />
          <div ref="editor"><UiTextarea v-model="draft.body" label="Mensagem" maxlength="4000" class="min-h-72" :error="state.fields.body" /></div>
          <div v-if="current.variables.length">
            <p class="mb-2 text-sm text-muted">Toque para inserir. O valor entra no envio.</p>
            <div class="flex flex-wrap gap-2">
              <button
                v-for="v in current.variables"
                :key="v.name"
                type="button"
                class="min-h-11 rounded-xl border border-line px-3 text-left text-sm transition hover:border-brand focus-visible:outline-2 focus-visible:outline-brand"
                @click="insert(v.name)"
              >
                <code class="font-semibold text-brand">{{ token(v.name) }}</code>
                <span class="ml-2 text-muted">{{ v.label }}{{ v.required ? ' (obrigatório)' : '' }}</span>
              </button>
            </div>
          </div>
          <UiButton v-if="!same(draft, current.default)" variant="danger" class="-ml-3 justify-self-start" @click="restore">Usar o texto padrão</UiButton>
          <button type="submit" class="hidden" tabindex="-1">Salvar</button>
        </form>
        <section id="painel-previa" class="gap-3 lg:grid" :class="view === 'previa' ? 'grid' : 'hidden'" aria-label="Prévia">
          <div>
            <p class="mb-1.5 text-sm font-medium">Prévia, com dados de exemplo</p>
            <p v-if="preview" class="font-semibold break-words">{{ preview.subject }}</p>
          </div>
          <EmailPreview v-if="preview" :html="preview.html" />
        </section>
      </div>
      <div class="mt-6 grid items-end gap-3 border-t border-line pt-5 sm:grid-cols-[minmax(0,1fr)_auto]">
        <UiInput v-model="to" label="Enviar este modelo como teste para" type="email" autocomplete="off" />
        <UiButton variant="secondary" :busy="state.busy" :disabled="!to" @click="test">Enviar teste</UiButton>
      </div>
      <p v-if="state.fields.to" role="alert" class="mt-1.5 text-sm text-danger">{{ state.fields.to }}</p>
      <UiAlert v-if="done" tone="success" class="mt-3">{{ done }}</UiAlert>
    </template>
  </UiCard>
</template>
