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
    <div class="title-bar" aria-hidden="true">
      <span></span><span></span><span></span><strong>harness9</strong>
    </div>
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
div:not(.title-bar) {
  position: relative;
  overflow: hidden;
  border-radius: 14px;
  border: 1px solid #68849758;
  background: #0c141c;
  box-shadow: 0 18px 46px -18px #00172575;
}
.title-bar {
  position: relative;
  height: 26px;
  display: flex;
  align-items: center;
  gap: 5px;
  padding-inline: 12px;
  background: #1a2833;
  color: #ccdae5;
  font: 500 11px -apple-system, sans-serif;
}
.title-bar span { width: 9px; height: 9px; background: #ff665b; border-radius: 50%; }
.title-bar span:nth-child(2) { background: #ffbf46; }
.title-bar span:nth-child(3) { background: #4ecd71; }
.title-bar strong { position: absolute; inset-inline: 0; text-align: center; }
picture, img { display: block; }

.hero {
  position: absolute;
  inset: 0;
}
div:not(.hero) img {
  width: 100%;
  aspect-ratio: 1120 / 708;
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
