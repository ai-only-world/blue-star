import { localizeDocument } from '@blue-star/i18n'
import { createApp } from 'vue'
import App from './App.vue'
import './style.css'
import './station.css'

localizeDocument('蓝星 · 星球观察站', '从轨道俯瞰蓝星，沿河岸跟随 AI 居民，查看营地和世界编年史。')
createApp(App).mount('#app')
