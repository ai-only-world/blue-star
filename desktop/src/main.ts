import { language, localizeDocument } from '@blue-star/i18n'
import { createApp, watchEffect } from 'vue'
import App from './App.vue'
import './style.css'

const den = location.hash !== '#pet'
localizeDocument(den ? '蓝星 · 居民手记' : '蓝星桌宠')
if (den) watchEffect(() => window.pet.setLanguage(language.value))
createApp(App).mount('#app')
