import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const carbonElements = new Set([
  'cds-tag', 'cds-search', 'cds-inline-notification', 'cds-table-skeleton',
  'cds-header-nav', 'cds-header-nav-item', 'cds-select', 'cds-select-item',
  'cds-breadcrumb', 'cds-breadcrumb-item', 'cds-breadcrumb-link', 'cds-button',
  'cds-tile', 'cds-clickable-tile', 'cds-link',
])

export default defineConfig({
  plugins: [vue({ template: { compilerOptions: { isCustomElement: tag => carbonElements.has(tag) } } })],
  server: {
    proxy: { '/api': process.env.PARTNERLEDGER_API_TARGET || 'http://127.0.0.1:8080' },
  },
})
