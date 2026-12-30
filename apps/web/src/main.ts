import { createApp } from 'vue'
import App from './App.vue'
import { closeBoot } from './lib/boot'
import './main.css'
import { router } from './router'

createApp(App).use(router).mount('#app')
void router.isReady().finally(closeBoot)
