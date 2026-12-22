<script setup lang="ts">
import { computed } from 'vue'
import { useData } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import MotionPicture from './MotionPicture.vue'

const { frontmatter, lang } = useData()
const hero = computed(() => frontmatter.value.hero?.image)
</script>

<template>
  <DefaultTheme.Layout>
    <template v-if="hero?.animation" #home-hero-image>
      <MotionPicture hero :src="hero.src" :animation="hero.animation" :alt="hero.alt"
                     :label="lang === 'zh-CN' ? '品牌动画' : 'Brand animation'" />
    </template>
  </DefaultTheme.Layout>
</template>
