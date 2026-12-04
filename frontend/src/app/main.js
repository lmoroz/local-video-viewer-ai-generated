import { createApp } from 'vue'
import '@/app/assets/css/styles.css'
import 'bootstrap-icons/font/bootstrap-icons.min.css'
// https://icons.getbootstrap.com/
import App from '@/app/App.vue'
import router from '@/app/providers/router'

createApp(App).use(router).mount('#app')
