import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'VITE_')
  return {
    plugins: [vue(), tailwindcss()],
    server: { proxy: { '/api': env.VITE_DEV_API_TARGET || 'http://127.0.0.1:8080' } },
  }
})
