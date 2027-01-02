<script setup lang="ts">
import { computed } from 'vue'
import { useData, withBase } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import MotionPicture from './MotionPicture.vue'

const { frontmatter, lang, page } = useData()
const hero = computed(() => frontmatter.value.hero?.image)
const zh = computed(() => lang.value === 'zh-CN')
const blog = computed(() => /^(zh\/)?blog\//.test(page.value.relativePath))
const section = computed(() => {
  if (blog.value) return zh.value ? '技术博客' : 'Engineering blog'
  return zh.value ? '使用指南' : 'Documentation'
})
const home = computed(() => withBase(zh.value ? '/zh/' : '/'))
</script>

<template>
  <DefaultTheme.Layout>
    <template v-if="hero?.animation" #home-hero-image>
      <MotionPicture hero :src="hero.src" :animation="hero.animation" :alt="hero.alt"
                     :label="zh ? 'Mac 工作台演示' : 'Mac workspace demo'" />
    </template>
    <template #doc-before>
      <nav class="doc-trail" :aria-label="zh ? '页面路径' : 'Breadcrumb'">
        <a :href="home">harness9</a><span aria-hidden="true">/</span>
        <a :href="home + (blog ? 'blog/' : 'docs/desktop-app.html')">{{ section }}</a>
      </nav>
    </template>
    <template #doc-footer-before>
      <nav class="doc-links" :aria-label="zh ? '常用入口' : 'Shortcuts'">
        <a :href="home + 'docs/desktop-app.html'">{{ zh ? 'Mac 工作台' : 'Mac workspace' }}</a>
        <a :href="home + 'docs/quick-start.html'">Go SDK</a>
        <a :href="home + 'docs/sse-protocol.html'">HTTP / SSE</a>
        <a :href="home + 'docs/sandbox.html'">{{ zh ? '沙箱与执行环境' : 'Execution environments' }}</a>
      </nav>
    </template>
    <template #not-found>
      <main class="missing">
        <strong>404</strong>
        <h1>{{ zh ? '这个页面已移动或不存在' : 'This page has moved or is missing' }}</h1>
        <a :href="home">{{ zh ? '返回首页' : 'Back to harness9' }}</a>
      </main>
    </template>
  </DefaultTheme.Layout>
</template>
