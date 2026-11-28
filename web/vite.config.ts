import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import {desktopDownloads} from './desktopDownloads'
import tailwindcss from '@tailwindcss/vite'

import { worldSkills } from './skillReleases'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'VITE_')
  return {
    plugins: [vue(), tailwindcss(), worldSkills(env.VITE_API_BASE_URL || '/'), desktopDownloads(env.VITE_PET_DOWNLOAD_BASE_URL)],
    server: { proxy: { '/api': env.VITE_DEV_API_TARGET || 'http://127.0.0.1:8080' } },
  }
})
