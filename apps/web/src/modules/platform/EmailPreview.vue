<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue'

/** A mensagem montada pelo servidor, isolada dos estilos da página. */
const props = defineProps<{ html: string }>()
const host = useTemplateRef('host')
let root: ShadowRoot | undefined

/**
 * A política de segurança recusa estilos escritos no HTML, que é como um e-mail
 * precisa ser. Aqui eles são aplicados um a um, e nada na mensagem é executado.
 */
function draw() {
  root ??= host.value!.attachShadow({ mode: 'open' })
  const parsed = new DOMParser().parseFromString(props.html.replaceAll(' style="', ' data-style="'), 'text/html')
  const copy = (from: Element): Node[] =>
    [...from.childNodes].flatMap((n): Node[] => {
      if (n.nodeType === Node.TEXT_NODE) return [document.createTextNode(n.textContent ?? '')]
      if (!(n instanceof Element) || !['DIV', 'P', 'SPAN', 'A', 'BR'].includes(n.tagName)) return []
      const el = document.createElement(n.tagName) // sem href: a prévia não navega
      el.style.cssText = n.getAttribute('data-style') ?? ''
      el.append(...copy(n))
      return [el]
    })
  root.replaceChildren(...copy(parsed.body))
}
onMounted(draw)
watch(() => props.html, draw)
</script>

<template><div ref="host" class="overflow-hidden rounded-xl border border-line" /></template>
