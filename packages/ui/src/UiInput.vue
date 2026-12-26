<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue'
import { maskEmail, validEmail } from './email'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ label: string; type?: string; error?: string; hint?: string }>()
const model = defineModel<string>({ required: true })
const id = useId()
const email = computed(() => props.type === 'email')
const password = computed(() => props.type === 'password')
const visible = ref(false)
/** Só avisa depois que a pessoa sai do campo; daí em diante, confere a cada tecla. */
const left = ref(false)
const note = computed(() => props.error || (email.value && left.value && model.value && !validEmail(model.value) ? 'Informe um e-mail válido, como nome@exemplo.com.' : ''))

async function onInput(event: Event) {
  const input = event.target as HTMLInputElement
  if (!email.value) return void (model.value = input.value)
  const caret = maskEmail(input.value.slice(0, input.selectionStart ?? undefined)).length
  model.value = maskEmail(input.value)
  if (input.value === model.value) return
  input.value = model.value
  await nextTick()
  input.setSelectionRange(caret, caret)
}
</script>

<template>
  <div>
    <label :for="id" class="mb-1.5 block text-sm font-medium text-ink">{{ label }}</label>
    <div class="relative">
      <!-- O e-mail usa "text": em "email" o navegador não informa a posição do cursor. -->
      <input
        :id="id"
        :value="model"
        :type="email || (password && visible) ? 'text' : (type ?? 'text')"
        :inputmode="email ? 'email' : undefined"
        :placeholder="email ? 'nome@exemplo.com' : undefined"
        :autocapitalize="email || password ? 'none' : undefined"
        :spellcheck="email || password ? false : undefined"
        v-bind="$attrs"
        :aria-invalid="!!note"
        :aria-describedby="note || hint ? `${id}-note` : undefined"
        class="min-h-12 w-full rounded-xl border bg-surface px-3 text-base text-ink placeholder:text-muted focus:outline-2 focus:outline-brand [&::-ms-reveal]:hidden"
        :class="[note ? 'border-danger' : 'border-field/60', password && 'pr-12']"
        @input="onInput"
        @blur="left = true"
      />
      <button
        v-if="password"
        type="button"
        :aria-label="visible ? 'Ocultar senha' : 'Mostrar senha'"
        :title="visible ? 'Ocultar senha' : 'Mostrar senha'"
        class="absolute inset-y-0 right-0 grid w-12 cursor-pointer place-items-center rounded-xl text-muted transition hover:text-ink focus-visible:outline-2 focus-visible:outline-brand"
        @mousedown.prevent
        @click="visible = !visible"
      >
        <svg viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z" />
          <path v-if="visible" d="M4 4l16 16" />
        </svg>
      </button>
    </div>
    <p v-if="note || hint" :id="`${id}-note`" class="mt-1.5 text-sm" :class="note ? 'text-danger' : 'text-muted'">
      {{ note || hint }}
    </p>
  </div>
</template>
