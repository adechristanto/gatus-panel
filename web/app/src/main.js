import { createApp } from 'vue'
import App from './App.vue'
import './index.css'
import './panel.css' // gatus-panel
import router from './router'

createApp(App).use(router).mount('#app')
