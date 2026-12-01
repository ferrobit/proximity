<template>
  <a-menu-item-group>
    <template #title>
      <span class="theme-group">{{ group.title }}
        <a v-if="group.source" :href="group.source" target="_blank" rel="noopener" class="theme-source" @click.stop>{{ group.license }}</a>
      </span>
    </template>
    <a-menu-item v-for="item in group.items" :key="item.id">
      <span class="theme-item">
        <span class="theme-swatch" :style="swatch(item)" />
        <span class="theme-name">{{ item.name }}</span>
        <CheckOutlined v-if="selected === item.id" :style="{ color }" />
        <a-tooltip v-if="group.key === 'custom'" title="Remove theme">
          <DeleteOutlined class="theme-remove" @click.stop="emit('remove', item)" />
        </a-tooltip>
      </span>
    </a-menu-item>
  </a-menu-item-group>
</template>

<script setup>
import { CheckOutlined, DeleteOutlined } from '@ant-design/icons-vue'

defineProps({ group: Object, selected: String, swatch: Function, color: String })
const emit = defineEmits(['remove'])
</script>

<style scoped>
.theme-group { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.theme-source { font-size: 11px; }
.theme-item { display: flex; align-items: center; gap: 8px; min-width: 220px; }
.theme-name { flex: 1; }
.theme-swatch { flex: none; width: 14px; height: 14px; border-radius: 4px; box-shadow: 0 0 0 1px rgba(128, 128, 128, .45); }
.theme-remove { opacity: .55; }
.theme-remove:hover { opacity: 1; color: #e5484d; }
</style>
