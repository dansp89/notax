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
    class="inline-flex min-h-11 items-center justify-center rounded-lg px-4 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-60"
    :class="{
      'bg-brand text-on-brand hover:bg-brand-strong': variant === 'primary',
      'border border-line bg-surface text-ink hover:bg-canvas': variant === 'secondary',
      'text-danger hover:bg-danger/10': variant === 'danger',
    }"
  >
    <slot />
  </button>
</template>
