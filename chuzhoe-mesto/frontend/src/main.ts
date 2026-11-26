import { createApp } from 'vue'
import './shared/style.css'

const page = /^\/admin\/?$/.test(window.location.pathname)
  ? import('./features/admin/AdminApp.vue')
  : import('./features/reporter/ReporterApp.vue')

void page.then(({ default: App }) => createApp(App).mount('#app'))
