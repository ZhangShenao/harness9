import { defineClientComponent, type Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import Layout from './Layout.vue'
import './style.css'

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app }) {
    app.component('Mermaid', defineClientComponent(() => import('./Diagram.vue')))
  },
} satisfies Theme
