import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// base './' ⇒ wails AssetServer 相对路径直接可用
export default defineConfig({
  base: './',
  plugins: [vue()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'chrome120',
  },
})
