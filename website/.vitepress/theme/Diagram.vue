<script setup lang="ts">
import { ref, watch } from 'vue'
import { useData } from 'vitepress'
import mermaid from 'mermaid'

const props = defineProps<{ id: string, graph: string }>()
const { isDark } = useData()
const svg = ref('')
const fallback = ref('')

watch([isDark, () => props.graph], async ([dark, graph], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  const source = decodeURIComponent(graph)
  mermaid.initialize({ startOnLoad: false, theme: dark ? 'dark' : 'default', securityLevel: 'strict' })
  try {
    const rendered = await mermaid.render(props.id, source)
    if (current) svg.value = rendered.svg
  } catch {
    if (current) {
      svg.value = ''
      fallback.value = source
    }
  }
}, { immediate: true })
</script>

<template>
  <div v-if="svg" v-html="svg" />
  <pre v-else>{{ fallback || '…' }}</pre>
</template>
