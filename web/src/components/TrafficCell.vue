<template>
  <div v-if="enabled" class="traffic-cell">
    <ArrowUpOutlined /><span class="num num-bytes">{{ bytes(traffic.upload) }}</span><span class="num num-rate muted">{{ rate(traffic.upload_rate) }}</span>
    <ArrowDownOutlined /><span class="num num-bytes">{{ bytes(traffic.download) }}</span><span class="num num-rate muted">{{ rate(traffic.download_rate) }}</span>
  </div>
  <span v-else class="muted">—</span>
</template>

<script setup>
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons-vue'
import { bytes, rate } from '../format'

defineProps({ traffic: { type: Object, default: () => ({}) }, enabled: { type: Boolean, default: true } })
</script>

<style scoped>
.traffic-cell { display: inline-grid; grid-template-columns: auto auto auto; align-items: center; column-gap: 8px; white-space: nowrap; }
</style>
