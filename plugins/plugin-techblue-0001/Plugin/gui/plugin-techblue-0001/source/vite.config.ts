import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 主题插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
export default defineConfig({
  plugins: [vue()],
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'chrome120',
  },
})
