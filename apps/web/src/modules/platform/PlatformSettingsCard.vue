<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, type PlatformSetting } from '../../lib/api'
import { useAction } from '../../lib/useAction'

/** Mostra só as chaves que começam com o prefixo. */
const props = defineProps<{ title: string; prefix: string }>()

const labels: Record<string, string> = {
  'auth.registration_enabled': 'Mostrar "Criar conta" na tela de entrada',
  'auth.password_reset_enabled': 'Mostrar "Esqueci a senha" na tela de entrada',
  'auth.session_idle_minutes': 'Sessão sem uso (minutos)',
  'auth.session_max_minutes': 'Duração máxima da sessão (minutos)',
  'auth.invite_days': 'Validade dos convites e do primeiro acesso (dias)',
  'auth.password_reset_minutes': 'Validade do link de senha (minutos)',
  'auth.email_verification_minutes': 'Validade da confirmação de e-mail (minutos)',
  'nfce.sefaz_lookup': 'Buscar na SEFAZ os dados das notas capturadas por QR Code',
  'nfe.distribution': 'Permitir a busca automática de NF-e com certificado digital',
  'retention.finished_jobs_days': 'Guardar tarefas concluídas (dias)',
  'retention.idempotency_hours': 'Guardar chaves de repetição (horas)',
  'retention.security_events_days': 'Guardar eventos de segurança (dias)',
  'retention.share_access_logs_days': 'Guardar acessos de contadores (dias)',
  'share.link_days': 'Validade padrão do link do contador (dias)',
  'share.link_max_days': 'Validade máxima do link do contador (dias)',
  'share.max_accesses': 'Acessos padrão por link',
  'share.max_failed_codes': 'Códigos errados até bloquear o link',
  'share.otp_attempts': 'Tentativas por código',
  'share.otp_minutes': 'Validade do código (minutos)',
  'share.otp_resend_seconds': 'Espera para reenviar o código (segundos)',
  'share.session_idle_minutes': 'Sessão do contador sem uso (minutos)',
  'share.session_max_minutes': 'Duração máxima da sessão do contador (minutos)',
}
const hints: Record<string, string> = {
  'nfe.distribution': 'Desligado, nenhum workspace busca notas. Cada um tem a própria configuração.',
  'auth.registration_enabled': 'Desligado, só entra quem você cadastrar ou convidar.',
  'auth.password_reset_enabled': 'Desligado, só você envia links de acesso, em Usuários. Se esquecer a sua própria senha, não haverá como recuperá-la por aqui.',
}
const items = ref<PlatformSetting[]>([])
const form = reactive<Record<string, string | boolean>>({})
const saved = ref(false)
const { state, run } = useAction()

function show(list: PlatformSetting[]) {
  items.value = list.filter((s) => s.key.startsWith(props.prefix))
  for (const s of items.value) form[s.key] = typeof s.value === 'boolean' ? s.value : String(s.value)
}
onMounted(() => run(async () => show((await api<{ items: PlatformSetting[] }>('GET', '/platform/settings')).items)))

const numbers = computed(() => items.value.filter((s) => s.min !== null))
const switches = computed(() => items.value.filter((s) => s.min === null))
/** Um texto que não é número segue como nulo, e a API aponta o campo. */
const parse = (v: string | boolean) => (typeof v === 'boolean' ? v : /^\d+$/.test(v.trim()) ? Number(v) : null)

function save() {
  saved.value = false
  return run(async () => {
    const values = Object.fromEntries(items.value.map((s) => [s.key, parse(form[s.key]!)] as const).filter(([key, v]) => v !== items.value.find((s) => s.key === key)!.value))
    show((await api<{ items: PlatformSetting[] }>('PATCH', '/platform/settings', { values })).items)
    saved.value = true
  })
}
</script>

<template>
  <UiCard :title="title">
    <form class="grid gap-4" novalidate @submit.prevent="save">
      <label v-for="s in switches" :key="s.key" class="flex min-h-11 cursor-pointer items-center gap-3">
        <input v-model="form[s.key]" type="checkbox" class="size-5 shrink-0 accent-brand" />
        <span>
          {{ labels[s.key] ?? s.key }}
          <span v-if="hints[s.key]" class="block text-sm text-muted">{{ hints[s.key] }}</span>
        </span>
      </label>
      <div v-if="numbers.length" class="grid items-end gap-4 sm:grid-cols-2">
        <UiInput
          v-for="s in numbers"
          :key="s.key"
          :model-value="String(form[s.key])"
          :label="labels[s.key] ?? s.key"
          inputmode="numeric"
          autocomplete="off"
          :error="state.fields[s.key]"
          @update:model-value="form[s.key] = $event"
        />
      </div>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiAlert v-else-if="saved" tone="success">Configurações salvas.</UiAlert>
      <UiButton type="submit" class="justify-self-start" :busy="state.busy" :disabled="!items.length">Salvar configurações</UiButton>
    </form>
  </UiCard>
</template>
