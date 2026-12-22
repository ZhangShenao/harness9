<script setup lang="ts">
import { ref } from 'vue'
import { withBase } from 'vitepress'

defineProps<{
  src: string
  animation: string
  alt: string
  label: string
  hero?: boolean
}>()
const animate = ref(true)
</script>

<template>
  <div :class="{ hero }">
    <picture>
      <source v-if="animate" media="(prefers-reduced-motion: no-preference)"
              :srcset="withBase(animation)" />
      <img class="image-src" :src="withBase(src)" :alt="alt" :loading="hero ? 'eager' : 'lazy'" />
    </picture>
    <button type="button" :aria-pressed="animate" :aria-label="label" @click="animate = !animate">
      <svg viewBox="0 0 20 20" width="16" height="16" fill="currentColor" aria-hidden="true">
        <path v-if="animate" d="M4 3h4v14H4zm8 0h4v14h-4z" />
        <path v-else d="M5 2l12 8-12 8z" />
      </svg>
    </button>
  </div>
</template>

<style scoped>
div {
  position: relative;
}
.hero {
  position: absolute;
  inset: 0;
}
div:not(.hero) img {
  width: 100%;
  aspect-ratio: 1200 / 620;
  border-radius: 14px;
}
button {
  position: absolute;
  right: 1%;
  bottom: 1.6%;
  display: grid;
  place-items: center;
  width: clamp(24px, 4vw, 36px);
  aspect-ratio: 1;
  border: 1px solid #ffffff52;
  border-radius: 50%;
  background: #041121cc;
  color: white;
}
button:hover, button:focus-visible {
  border-color: #78f3d2;
  color: #78f3d2;
}
@media (prefers-reduced-motion: reduce) {
  button { display: none; }
}
</style>
