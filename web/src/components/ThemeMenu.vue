<template>
  <a-dropdown :trigger="['click']" placement="bottomRight" v-model:open="open">
    <a-button type="text" class="header-button" :title="`Theme: ${current}`" aria-label="Theme">
      <template #icon><BgColorsOutlined /></template>
    </a-button>
    <template #overlay>
      <a-menu class="theme-menu" :selected-keys="[themeState.selected]" @click="choose">
        <template v-for="section in sections" :key="section.key">
          <a-sub-menu v-if="section.category" :key="section.key" popup-class-name="theme-menu-popup">
            <template #title>
              <span class="theme-item theme-section">
                <span class="theme-swatches"><span v-for="item in section.preview" :key="item.id" class="theme-swatch" :style="swatch(item)" /></span>
                <span class="theme-name">{{ section.title }}</span>
                <CheckOutlined v-if="section.active" :style="{ color: token.colorPrimary }" />
              </span>
            </template>
            <ThemeGroup v-for="group in section.groups" :key="group.key" :group="group" :selected="themeState.selected"
              :swatch="swatch" :color="token.colorPrimary" @remove="remove" />
          </a-sub-menu>
          <template v-else>
            <ThemeGroup v-for="group in section.groups" :key="group.key" :group="group" :selected="themeState.selected"
              :swatch="swatch" :color="token.colorPrimary" @remove="remove" />
          </template>
        </template>
        <a-menu-divider />
        <a-menu-item key="load"><UploadOutlined /> Load VS Code theme…</a-menu-item>
      </a-menu>
    </template>
  </a-dropdown>
  <input ref="picker" type="file" accept=".json,.jsonc,application/json" multiple hidden @change="picked" />
</template>

<script setup>
import { computed, ref } from 'vue'
import { message, theme } from 'ant-design-vue'
import { BgColorsOutlined, CheckOutlined, UploadOutlined } from '@ant-design/icons-vue'
import ThemeGroup from './ThemeGroup.vue'
import { themeCategories, themeGroups } from '../themes/catalog'
import { deleteTheme, loadThemeFiles, selectTheme, themeState, themes } from '../themes/state'

const { token } = theme.useToken()
const open = ref(false)
const picker = ref()

const groups = computed(() => themeGroups.map((group) => ({ ...group, items: themes.value.filter((item) => item.group === group.key) }))
  .filter((group) => group.items.length))
const sections = computed(() => {
  const result = []
  for (const group of groups.value) {
    const category = themeCategories.find((item) => item.key === group.category)
    const last = result[result.length - 1]
    if (last && last.category && category && last.key === `category:${category.key}`) last.groups.push(group)
    else if (category) result.push({ key: `category:${category.key}`, category: category.key, title: category.title, groups: [group] })
    else result.push({ key: `group:${group.key}`, groups: [group] })
  }
  for (const section of result) {
    const items = section.groups.flatMap((group) => group.items)
    section.preview = section.groups.map((group) => group.items[group.items.length - 1]).slice(0, 4)
    section.active = items.some((item) => item.id === themeState.selected)
  }
  return result
})
const current = computed(() => (themes.value.find((item) => item.id === themeState.selected) || { name: 'System' }).name)

function swatch(item) {
  if (item.system) return { background: 'linear-gradient(135deg, #ffffff 50%, #141414 50%)' }
  const background = item.token.colorBgContainer || (item.dark ? '#141414' : '#ffffff')
  return { background: `linear-gradient(135deg, ${background} 55%, ${item.token.colorPrimary} 55%)` }
}

function choose({ key }) {
  if (key === 'load') {
    open.value = false
    picker.value.value = ''
    picker.value.click()
    return
  }
  selectTheme(key)
}

async function picked(event) {
  if (!event.target.files.length) return
  try {
    const names = await loadThemeFiles(event.target.files)
    message.success(names.length === 1 ? `Theme '${names[0]}' loaded` : `${names.length} themes loaded`)
  } catch (error) {
    message.error(`Cannot load the theme: ${error.message}`)
  }
}

function remove(item) {
  deleteTheme(item.id)
  message.success(`Theme '${item.name}' removed`)
}
</script>

<style scoped>
.theme-group { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.theme-source { font-size: 11px; }
.theme-item { display: flex; align-items: center; gap: 8px; min-width: 220px; }
.theme-name { flex: 1; }
.theme-swatches { display: inline-flex; flex: none; gap: 3px; }
.theme-section { display: inline-flex; width: 100%; padding-right: 16px; vertical-align: middle; }
.theme-swatch { flex: none; width: 14px; height: 14px; border-radius: 4px; box-shadow: 0 0 0 1px rgba(128, 128, 128, .45); }
.theme-remove { opacity: .55; }
.theme-remove:hover { opacity: 1; color: #e5484d; }
</style>

<style>
.theme-menu, .theme-menu-popup .ant-dropdown-menu-sub, .theme-menu-popup .ant-menu-sub { max-height: 70vh; overflow-y: auto; }
</style>
