import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// TCP 数据监控器插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
// 产物以相对路径加载：tss-plugin://<pluginId>/index.html
export default defineConfig({
  plugins: [vue()],
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'chrome120',
  },
})
