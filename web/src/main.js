import { createApp } from 'vue'
import 'ant-design-vue/dist/reset.css'
import App from './App.vue'
import { components } from './antd.js'
import './style.css'

const app = createApp(App)
for (const component of components) app.use(component)
app.mount('#app')
