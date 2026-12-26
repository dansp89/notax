<script setup lang="ts">
withDefaults(
  defineProps<{ variant?: 'primary' | 'secondary' | 'danger'; type?: 'button' | 'submit'; busy?: boolean; disabled?: boolean }>(),
  { variant: 'primary', type: 'button' },
)
</script>

<template>
  <button
    :type="type"
    :disabled="disabled || busy"
    :aria-busy="busy || undefined"
    class="inline-flex min-h-12 items-center justify-center rounded-xl px-5 font-semibold transition active:scale-[.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-60 disabled:active:scale-100"
    :class="{
      'bg-brand text-on-brand hover:bg-brand-strong': variant === 'primary',
      'bg-brand/12 text-brand hover:bg-brand/20': variant === 'secondary',
      'text-danger hover:bg-danger/10': variant === 'danger',
    }"
  >
    <slot />
  </button>
</template>
