import { createApp, h } from 'vue'
import 'element-plus/theme-chalk/base.css'
import 'element-plus/theme-chalk/el-dialog.css'
import 'element-plus/theme-chalk/el-overlay.css'
import './ui/theme.css'
import './style.css'
import './ui/carbon.css'
import { entrances } from './entrances.js'
import { reloadOnSessionChange } from './auth-session.js'
import { autogrow } from './ui/autogrow.js'

try {
  localStorage.removeItem('partnerledger.channel.demo.v1')
  localStorage.removeItem('partnerledger-retail-demo-session-v1')
} catch {}

window.addEventListener('pageshow', reloadOnSessionChange)

const path = window.location.pathname.replace(/\/+$/, '') || '/'
const pages = {
  '/': ['软件渠道协作平台', () => import('./Portal.vue')],
  '/retail-store': ['厂商订购专区', () => import('./live/RetailStore.vue')],
  '/ui': ['UI 组件库', () => import('./UiGallery.vue')],
  '/tables': ['表格工作台', () => import('./tables/TableStudio.vue')],
  '/login': ['登录', () => import('./LiveApp.vue')],
  '/register': ['注册', () => import('./LiveApp.vue'), { mode: 'register' }],
}
for (const { role, label } of entrances) {
  pages['/login/' + role] = [label + '登录', () => import('./LiveApp.vue'), { role }]
  pages['/register/' + role] = [label + '注册', () => import('./LiveApp.vue'), { role, mode: 'register' }]
}
const route = pages[path]
const root = document.getElementById('app')
root.classList.toggle('inner-page', path !== '/')
root.classList.toggle('carbon-ui', !route || ['/retail-store', '/tables', '/ui'].includes(path))

function mount(component, props) {
  createApp(component, props).directive('autogrow', autogrow).mount(root)
}

if (route) {
  const [title, load, props] = route
  document.title = title + ' · 渠智链'
  load().then(({ default: component }) => mount(component, props)).catch(() => {
    root.textContent = '页面加载失败，请刷新重试。'
  })
} else {
  document.title = '页面不存在 · 渠智链'
  mount({
    render: () => h('main', { class: 'content' }, [h('h1', '页面不存在'), h('p', '请从平台首页选择工作台入口。'), h('a', { href: '/' }, '返回首页')]),
  })
}
