<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import StatusPill from '../../components/StatusPill.vue'
import { api, type PhotoReader } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { once, one } from '../../lib/live'
import { saveAll, useSave } from '../../lib/saving'
import { useAction } from '../../lib/useAction'

/** Opção que abre o campo para digitar qualquer modelo. */
const OTHER = '-'
const path = '/platform/photo-reader'

const reader = ref<PhotoReader>()
const form = reactive({ provider: '', url: '', model: '', token: '' })
const typing = ref(false)
const presets = computed(() => reader.value?.presets ?? [])
const preset = computed(() => presets.value.find((p) => p.provider === form.provider))
const saved = (): typeof form => {
  const r = reader.value!, first = r.presets[0]!
  return r.configured ? { provider: r.provider, url: r.url, model: r.model, token: '' } : { provider: first.provider, url: first.url, model: first.models[0]?.id ?? '', token: '' }
}
const listed = () => !!preset.value?.models.some((m) => m.id === form.model)
function reset() {
  Object.assign(form, saved())
  typing.value = !listed()
}
const show = (r: PhotoReader) => {
  reader.value = r
  reset()
}
const { state, run } = useAction()
onMounted(() => run(async () => show(await once(one<PhotoReader>(path)))))

const provider = computed({
  get: () => form.provider,
  set: (value) => {
    if (value === form.provider) return
    const r = reader.value!, next = presets.value.find((p) => p.provider === value)!
    const back = r.configured && r.provider === value
    Object.assign(form, { provider: value, url: back ? r.url : next.url, model: back ? r.model : (next.models[0]?.id ?? ''), token: '' })
    typing.value = !listed()
  },
})
const models = computed(() => [...(preset.value?.models ?? []).map((m) => ({ value: m.id, label: m.label })), { value: OTHER, label: 'Outro modelo…' }])
const model = computed({
  get: () => (typing.value ? OTHER : form.model),
  set: (value) => {
    typing.value = value === OTHER
    form.model = typing.value ? '' : value
  },
})

const changed = computed(() => !!reader.value && JSON.stringify(form) !== JSON.stringify(saved()))
const done = ref('')
const save = () => {
  done.value = ''
  return run(async () => show(await api<PhotoReader>('PUT', path, { ...form })))
}
useSave({ dirty: () => changed.value, save, discard: reset })

const testing = ref(false)
/** Confere de uma vez endereço, token e modelo, com o que está na tela, mesmo sem salvar. */
async function test() {
  done.value = ''
  testing.value = true
  const draft = changed.value || !reader.value?.configured
  await run(async () => {
    const r = await api<{ model: string; milliseconds: number }>('POST', `${path}/test`, draft ? { reader: { ...form } } : {})
    done.value = `Tudo certo. O token foi aceito, e o modelo ${r.model} leu a chave do cupom de teste em ${(r.milliseconds / 1000).toLocaleString('pt-BR', { maximumFractionDigits: 1 })} s.${draft ? ' Falta salvar.' : ''}`
  })
  testing.value = false
}
const remove = () =>
  confirmAction({ title: 'Remover a chave?', text: 'O token é apagado, e as fotos voltam a ser lidas só no aparelho.', confirm: 'Remover', danger: true }, async () => {
    done.value = ''
    show(await api<PhotoReader>('DELETE', path))
  })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiCard>
      <div class="mb-2 flex flex-wrap items-center gap-2">
        <h2 class="mr-auto font-semibold">Leitura de fotos por IA</h2>
        <StatusPill v-if="reader" :tone="reader.configured ? 'brand' : 'neutral'">{{ reader.configured ? 'Ligada' : 'Desligada' }}</StatusPill>
      </div>
      <p class="mb-4 text-sm text-muted">Lê a chave de acesso quando o aparelho não consegue. Só essas fotos são enviadas ao provedor, que cobra pelo uso na sua conta.</p>
      <LoadingShimmer v-if="!reader && !state.error" kind="form" :count="4" />
      <form v-if="reader" class="grid items-start gap-4 sm:grid-cols-2" novalidate @submit.prevent="saveAll">
        <UiCombobox v-model="provider" label="Provedor" :options="presets.map((p) => ({ value: p.provider, label: p.label }))" />
        <UiInput v-model="form.url" label="URL" type="url" autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="https://api.exemplo.com/v1" :error="state.fields.url" />
        <div class="grid gap-4">
          <UiCombobox v-if="preset?.models.length" v-model="model" label="Modelo" :options="models" />
          <UiInput v-if="typing" v-model="form.model" :label="preset?.models.length ? 'Nome do modelo' : 'Modelo'" autocomplete="off" autocapitalize="none" spellcheck="false" hint="Precisa aceitar imagens." :error="state.fields.model" />
        </div>
        <UiInput v-model="form.token" label="Token da API" type="password" autocomplete="new-password" :hint="reader.configured ? 'Já guardado. Em branco, continua o mesmo.' : 'Fica cifrado e nunca é mostrado de novo.'" :error="state.fields.token" />
        <button type="submit" class="hidden" tabindex="-1">Salvar</button>
      </form>
      <div v-if="reader" class="actions mt-5">
        <UiButton variant="secondary" :busy="testing" :disabled="state.busy" @click="test">{{ testing ? 'Testando…' : 'Testar' }}</UiButton>
        <UiButton v-if="reader.configured" variant="danger" :disabled="state.busy" @click="remove">Remover chave</UiButton>
      </div>
    </UiCard>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-else-if="Object.keys(state.fields).length" tone="error">Confira os campos indicados.</UiAlert>
    <UiAlert v-if="done" tone="success">{{ done }}</UiAlert>
  </div>
</template>
