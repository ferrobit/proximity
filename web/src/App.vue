<template>
  <a-config-provider :theme="theme">
    <TonePalette />
    <a-layout v-if="session.loaded" class="shell">
      <a-layout-header class="header" :style="chromeStyle">
        <div class="brand">
          <Logo :size="34" :dark="dark" />
          <span class="brand-name">Proximity</span>
        </div>
        <div class="header-stats" v-if="overview">
          <a-tooltip :title="broken.names.length ? `Not working: ${broken.names.join(', ')}` : 'Outbounds in good state / enabled'">
            <span :class="['stat', broken.tone && `stat-${broken.tone}`]" @click="broken.tone && navigate('outbounds')">
              <ExclamationCircleFilled v-if="broken.tone" /><ExportOutlined v-else />
              {{ overview.counts.outbounds_up }}/{{ overview.counts.outbounds_enabled }}
            </span>
          </a-tooltip>
          <a-tooltip title="Upload rate">
            <span class="stat"><ArrowUpOutlined /> <span class="num num-rate">{{ rate(overview.total.upload_rate) }}</span></span>
          </a-tooltip>
          <a-tooltip title="Download rate">
            <span class="stat"><ArrowDownOutlined /> <span class="num num-rate">{{ rate(overview.total.download_rate) }}</span></span>
          </a-tooltip>
          <a-tooltip title="Active connections">
            <span class="stat"><SwapOutlined /> <span class="num num-count">{{ overview.total.connections }}</span></span>
          </a-tooltip>
          <a-tooltip v-if="overview.capture" title="All outgoing connections of the host are routed through Proximity">
            <span class="stat"><GatewayOutlined /> transparent</span>
          </a-tooltip>
          <a-tooltip :title="overview.failure || overview.router.message || 'Router service state'">
            <span class="stat">
              <a-badge :status="routerBadge" />
              <span>router {{ overview.router.running ? 'running' : 'stopped' }}</span>
            </span>
          </a-tooltip>
        </div>
        <div class="header-user">
          <ThemeMenu />
          <a-dropdown v-if="session.level > 0">
            <a-button type="text" class="header-button">
              <UserOutlined /> {{ session.user }}
              <a-tag :color="roleColors[session.role]" style="margin-left: 8px">{{ session.role }}</a-tag>
            </a-button>
            <template #overlay>
              <a-menu>
                <a-menu-item key="password" @click="passwordOpen = true"><KeyOutlined /> Change password</a-menu-item>
                <a-menu-item key="logout" @click="logout"><LogoutOutlined /> Sign out</a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <a-button v-else type="primary" @click="loginOpen = true">
            <template #icon><LoginOutlined /></template>Sign in
          </a-button>
        </div>
      </a-layout-header>
      <a-layout>
        <a-layout-sider :theme="dark ? 'dark' : 'light'" :width="210" collapsible v-model:collapsed="collapsed"
          :class="{ 'themed-sider': activeTheme.chrome.sider }" :style="chromeStyle">
          <a-menu mode="inline" :theme="dark ? 'dark' : 'light'" :selected-keys="[section]" @click="navigate($event.key)">
            <a-menu-item v-for="item in visibleSections" :key="item.key">
              <component :is="item.icon" /><span>{{ item.title }}</span>
            </a-menu-item>
          </a-menu>
        </a-layout-sider>
        <a-layout>
          <a-layout-content class="content">
            <a-alert v-if="problems.items.length" type="warning" show-icon :closable="isAdmin()" class="problems" @close="dismissProblems">
              <template #message>Proximity started with a damaged configuration: {{ problems.items.length }} {{ problems.items.length === 1 ? 'problem' : 'problems' }}</template>
              <template #description>
                <div v-for="(item, index) in problems.items" :key="index">
                  <b>{{ item.kind }} '{{ item.id }}'</b> — {{ item.kept ? 'kept, but does not work' : 'dropped' }}: {{ item.reason }}
                </div>
                <div class="muted">The file as it was before the start is kept in the settings folder as {{ problems.backup }}.
                  <template v-if="isAdmin()">Close this message when you have read it.</template></div>
              </template>
            </a-alert>
            <a-result v-if="locked" status="403" title="Sign in required" sub-title="This instance does not allow anonymous access.">
              <template #extra>
                <div style="max-width: 320px; margin: 0 auto; text-align: left"><LoginForm @done="afterLogin" /></div>
              </template>
            </a-result>
            <component v-else :is="currentView" :overview="overview" @refresh="refreshOverview" />
          </a-layout-content>
          <a-layout-footer class="footer">
            <span>Proximity {{ session.version }} · © {{ year }} Proximity project</span>
            <span>page generated in {{ metrics.total.toFixed(0) }} ms (server {{ metrics.server.toFixed(2) }} ms)</span>
          </a-layout-footer>
        </a-layout>
      </a-layout>
      <a-modal v-model:open="loginOpen" title="Sign in" :footer="null" :width="380" destroy-on-close>
        <LoginForm @done="afterLogin" />
      </a-modal>
      <a-modal :open="session.setup" title="Create Administrator Account" ok-text="Create account" :closable="false" :mask-closable="false"
        :keyboard="false" :cancel-button-props="{ style: { display: 'none' } }" :confirm-loading="busy" @ok="createAdministrator">
        <a-alert type="info" show-icon style="margin-bottom: 16px" message="Proximity has no users yet. Create the first account to continue." />
        <a-form ref="setupForm" layout="vertical" :model="setup">
          <a-form-item label="User name" name="username" :rules="[{ required: true, pattern: /^[a-z0-9][a-z0-9_.-]{0,31}$/, message: 'Lower-case letters, digits, _ . - (up to 32)' }]">
            <a-input v-model:value="setup.username" autocomplete="username" />
          </a-form-item>
          <a-form-item label="Role">
            <a-select value="administrator" disabled :options="[{ value: 'administrator', label: 'Administrator — all access' }]" />
          </a-form-item>
          <a-form-item label="Password" name="password" :rules="[{ required: true, min: 6, message: 'At least 6 characters' }]">
            <a-input-password v-model:value="setup.password" autocomplete="new-password" />
          </a-form-item>
          <a-form-item label="Repeat password" name="confirm" :rules="[{ validator: checkSetup }]">
            <a-input-password v-model:value="setup.confirm" autocomplete="new-password" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal v-model:open="passwordOpen" title="Change password" ok-text="Change" :confirm-loading="busy" destroy-on-close @ok="changePassword">
        <a-form ref="passwordForm" layout="vertical" :model="password">
          <a-form-item label="Current password" name="current" :rules="[{ required: true, message: 'Enter current password' }]">
            <a-input-password v-model:value="password.current" autocomplete="current-password" />
          </a-form-item>
          <a-form-item label="New password" name="password" :rules="[{ required: true, min: 6, message: 'At least 6 characters' }]">
            <a-input-password v-model:value="password.password" autocomplete="new-password" />
          </a-form-item>
          <a-form-item label="Repeat new password" name="repeat" :rules="[{ validator: checkRepeat }]">
            <a-input-password v-model:value="password.repeat" autocomplete="new-password" />
          </a-form-item>
        </a-form>
      </a-modal>
    </a-layout>
  </a-config-provider>
</template>

<script setup>
import { computed, h, onMounted, onUnmounted, reactive, ref, watch, watchEffect } from 'vue'
import { Button, message, notification, theme as antTheme } from 'ant-design-vue'
import {
  ArrowDownOutlined, ArrowUpOutlined, ContainerOutlined, DashboardOutlined, ExclamationCircleFilled, ExportOutlined, GatewayOutlined,
  ImportOutlined, KeyOutlined, LoginOutlined, LogoutOutlined, SettingOutlined, SwapOutlined, ToolOutlined, UserOutlined
} from '@ant-design/icons-vue'
import { api, events, isAdmin, loadSession, metrics, session } from './api'
import { rate } from './format'
import { linkTone } from './states'
import Logo from './components/Logo.vue'
import TonePalette from './components/TonePalette.vue'
import ThemeMenu from './components/ThemeMenu.vue'
import { activeTheme } from './themes/state'
import { syntaxScopes } from './themes/vscode'
import LoginForm from './components/LoginForm.vue'
import Dashboard from './views/Dashboard.vue'
import Outbounds from './views/Outbounds.vue'
import Routes from './views/Routes.vue'
import Inbounds from './views/Inbounds.vue'
import Statics from './views/Statics.vue'
import Settings from './views/Settings.vue'
import Tools from './views/Tools.vue'

const sections = [
  { key: 'dashboard', title: 'Dashboard', icon: DashboardOutlined, view: Dashboard, level: 0 },
  { key: 'outbounds', title: 'Outbounds', icon: ExportOutlined, view: Outbounds, level: 1 },
  { key: 'routes', title: 'Routes', icon: SwapOutlined, view: Routes, level: 1 },
  { key: 'inbounds', title: 'Inbounds', icon: ImportOutlined, view: Inbounds, level: 1 },
  { key: 'statics', title: 'Statics', icon: ContainerOutlined, view: Statics, level: 1 },
  { key: 'tools', title: 'Tools', icon: ToolOutlined, view: Tools, level: 2 },
  { key: 'settings', title: 'Settings', icon: SettingOutlined, view: Settings, level: 1 }
]
const aliases = { endpoints: 'outbounds', filters: 'routes', fallbacks: 'routes', users: 'settings' }
const roleColors = { administrator: 'red', operator: 'blue', user: 'green' }
const year = new Date().getFullYear()
const chromeDefaults = { header: '#0b1f2a', headerText: '#e6f4f3', headerStrong: '#fff', headerMuted: '#b9d8d6', headerBorder: 'transparent', siderBorder: 'transparent', siderAccent: 'transparent' }
const collapsed = ref(false)
const section = ref('dashboard')
const overview = ref(null)
const problems = ref({ items: [], backup: '' })
const loginOpen = ref(false)
const passwordOpen = ref(false)
const busy = ref(false)
const passwordForm = ref()
const password = reactive({ current: '', password: '', repeat: '' })
const setupForm = ref()
const setup = reactive({ username: 'admin', password: '', confirm: '' })
const reloadDelay = 5
let stale = false
let timer = null

const dark = computed(() => activeTheme.value.dark)
const theme = computed(() => ({
  algorithm: dark.value ? antTheme.darkAlgorithm : antTheme.defaultAlgorithm,
  token: { colorPrimary: '#0e9f97', borderRadius: 8, ...activeTheme.value.token },
  components: activeTheme.value.components
}))
const chromeStyle = computed(() => {
  const chrome = { ...chromeDefaults, ...activeTheme.value.chrome }
  return {
    '--header-bg': chrome.header, '--header-text': chrome.headerText, '--header-strong': chrome.headerStrong,
    '--header-muted': chrome.headerMuted, '--header-border': chrome.headerBorder, '--sider-bg': chrome.sider, '--sider-border': chrome.siderBorder, '--sider-accent': chrome.siderAccent,
    '--sider-trigger-bg': chrome.siderTrigger, '--sider-trigger-text': chrome.siderTriggerText
  }
})
const broken = computed(() => {
  const outbounds = overview.value && overview.value.outbounds ? overview.value.outbounds : []
  const bad = outbounds.filter((item) => linkTone(item) === 'bad')
  const busy = outbounds.filter((item) => item.enabled && item.status && item.status.state === 'reconnecting')
  return { tone: bad.length ? 'bad' : busy.length ? 'warn' : '', names: [...bad, ...busy].map((item) => item.id) }
})
const visibleSections = computed(() => sections.filter((item) => session.level >= item.level))
const locked = computed(() => session.level === 0 && !session.anonymous_dashboard)
const currentView = computed(() => {
  const found = visibleSections.value.find((item) => item.key === section.value)
  return (found || sections[0]).view
})
const routerBadge = computed(() => {
  if (overview.value && overview.value.router.stopped) return 'default'
  if (!overview.value || !overview.value.router.running) return 'error'
  return overview.value.failure ? 'warning' : 'success'
})

function navigate(key) {
  section.value = key
  window.location.hash = `#/${key}`
}

function readHash() {
  const hash = window.location.hash.replace(/^#\/?/, '')
  const key = aliases[hash] || hash
  section.value = visibleSections.value.some((item) => item.key === key) ? key : 'dashboard'
}

const reloadPage = () => window.location.reload()

// NOTE: An update or a restart of Proximity goes before the input of the user: the page says
// that unsaved changes are lost and reloads itself. The notice lies above an open dialog.
function markStale() {
  if (stale) return
  stale = true
  notification.warning({ key: 'stale', duration: 0, message: 'Proximity was restarted or updated',
    description: `The page reloads in ${reloadDelay} seconds. Unsaved changes, also in open dialogs, will be lost.`,
    btn: () => h(Button, { type: 'primary', size: 'small', onClick: reloadPage }, () => 'Reload now') })
  setTimeout(reloadPage, reloadDelay * 1000)
}

async function refreshOverview() {
  if (locked.value) {
    overview.value = null
    return
  }
  try {
    overview.value = await api.get('/api/dashboard', section.value !== 'dashboard')
  } catch (error) {
    overview.value = overview.value || null
  }
}

async function loadProblems() {
  try {
    problems.value = session.level > 0 ? await api.get('/api/problems', true) : { items: [], backup: '' }
  } catch (error) {
    problems.value = { items: [], backup: '' }
  }
}

async function dismissProblems() {
  try {
    await api.remove('/api/problems')
  } catch (error) {
    message.error(error.message)
  }
  await loadProblems()
}

async function afterLogin() {
  loginOpen.value = false
  readHash()
  await refreshOverview()
}

async function logout() {
  await api.post('/api/logout')
  await loadSession()
  section.value = 'dashboard'
  await refreshOverview()
}

async function checkRepeat(rule, value) {
  if (value !== password.password) {
    throw new Error('Passwords do not match')
  }
}

async function checkSetup(rule, value) {
  if (value !== setup.password) {
    throw new Error('Passwords do not match')
  }
}

async function createAdministrator() {
  try {
    await setupForm.value.validate()
  } catch (failure) {
    return
  }
  busy.value = true
  try {
    await api.post('/api/setup', setup)
    Object.assign(setup, { password: '', confirm: '' })
    await loadSession()
    readHash()
    await refreshOverview()
    message.success('Administrator account created')
  } catch (error) {
    message.error(error.message)
  } finally {
    busy.value = false
  }
}

async function changePassword() {
  try {
    await passwordForm.value.validate()
  } catch (failure) {
    return
  }
  busy.value = true
  try {
    await api.post('/api/password', { current: password.current, password: password.password, confirm: password.repeat })
    Object.assign(password, { current: '', password: '', repeat: '' })
    passwordOpen.value = false
    message.success('Password changed, sign in again')
    await loadSession()
    section.value = 'dashboard'
    loginOpen.value = true
  } catch (error) {
    message.error(error.message)
  } finally {
    busy.value = false
  }
}

watch(() => session.level, loadProblems)

watchEffect(() => {
  const syntax = activeTheme.value.syntax
  for (const name of Object.keys(syntaxScopes)) {
    if (syntax[name]) document.documentElement.style.setProperty(`--syntax-${name}`, syntax[name])
    else document.documentElement.style.removeProperty(`--syntax-${name}`)
  }
  document.documentElement.style.setProperty('--theme-primary', theme.value.token.colorPrimary)
  // NOTE: "only" keeps the forced dark mode of the browser away from the chosen theme.
  const scheme = dark.value ? 'only dark' : 'only light'
  document.documentElement.style.colorScheme = scheme
  const meta = document.querySelector('meta[name="color-scheme"]')
  if (meta) meta.setAttribute('content', scheme)
})

onMounted(async () => {
  events.unauthorized = async () => {
    await loadSession()
    readHash()
  }
  events.restarted = markStale
  await loadSession()
  readHash()
  window.addEventListener('hashchange', readHash)
  await refreshOverview()
  timer = setInterval(refreshOverview, 3000)
})

onUnmounted(() => {
  clearInterval(timer)
  window.removeEventListener('hashchange', readHash)
})
</script>

<style scoped>
.shell { min-height: 100vh; }
.header { display: flex; align-items: center; gap: 24px; padding: 0 20px; color: var(--header-text); background: var(--header-bg);
  box-shadow: inset 0 -1px 0 var(--header-border); }
.brand { display: flex; align-items: center; gap: 10px; min-width: 170px; }
.brand-name { font-size: 20px; font-weight: 700; letter-spacing: .5px; color: var(--header-strong); }
.header-stats { display: flex; align-items: center; gap: 20px; flex: 1; font-size: 13px; white-space: nowrap; overflow: hidden; }
.header-stats .stat { display: inline-flex; align-items: center; gap: 6px; color: var(--header-muted); }
.header-stats :deep(.ant-badge-status-text) { display: none; }
.header-stats .stat-bad, .header-stats .stat-warn { align-self: center; line-height: 22px; padding: 2px 10px; border-radius: 999px; color: var(--header-strong); cursor: pointer; font-weight: 600; }
.header-stats .stat-bad { background: color-mix(in srgb, var(--tone-bad, #e5484d) 30%, transparent); box-shadow: inset 0 0 0 1px var(--tone-bad, #e5484d); }
.header-stats .stat-warn { background: color-mix(in srgb, var(--tone-warn, #f5a524) 28%, transparent); box-shadow: inset 0 0 0 1px var(--tone-warn, #f5a524); }
.header-user { display: flex; align-items: center; gap: 8px; margin-left: auto; }
.header-user :deep(.header-button) { color: var(--header-text) !important; }
.themed-sider { background: var(--sider-bg); }
.themed-sider::after { content: ''; position: absolute; top: 0; bottom: 0; inset-inline-end: 0; width: 1px; background: var(--sider-border); pointer-events: none; }
.themed-sider :deep(.ant-menu-inline) { border-inline-end: none; }
.themed-sider :deep(.ant-menu-item-selected::before) { content: ''; position: absolute; inset-inline-start: 6px; top: 50%; width: 3px; height: 18px;
  margin-top: -9px; border-radius: 3px; background: var(--sider-accent); }
.themed-sider :deep(.ant-layout-sider-trigger) { background: var(--sider-trigger-bg); color: var(--sider-trigger-text);
  box-shadow: inset -1px 0 0 var(--sider-border), inset 0 1px 0 var(--sider-border); }
.content { padding: 24px; }
.problems { margin-bottom: 16px; }
.footer { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; padding: 12px 24px; font-size: 12px; opacity: .75; }
</style>
