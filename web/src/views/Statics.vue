<template>
  <div>
    <h2 class="pane-title"><ContainerOutlined /> Statics</h2>
    <div class="toolbar">
      <a-button v-if="canEdit()" type="primary" @click="open(null)"><template #icon><PlusOutlined /></template>Add site</a-button>
      <a-button @click="load"><template #icon><ReloadOutlined /></template>Refresh</a-button>
      <a-button @click="downloadAuthority"><template #icon><SafetyCertificateOutlined /></template>CA certificate</a-button>
      <span class="spacer" />
      <span class="muted">Static site: Proximity answers its hosts itself, with the files below. Its route stands at the top of Routes.</span>
    </div>
    <a-table :columns="columns" :data-source="statics" row-key="id" size="middle" :pagination="false" :loading="loading" :custom-row="drag.customRow" :scroll="{ x: 1100 }"
      :row-class-name="(record) => rowTone(record.enabled ? 'good' : 'off', record.enabled)">
      <template #bodyCell="{ column, record, index }">
        <template v-if="column.key === 'order'">
          <a-tooltip :title="canEdit() ? 'Drag to change the order' : ''" placement="right">
            <span v-bind="drag.handle(index)"><HolderOutlined /></span>
          </a-tooltip>
        </template>
        <template v-else-if="column.key === 'enabled'">
          <a-switch size="small" :checked="record.enabled" :disabled="!canEdit()" @change="toggle(record, $event)" />
        </template>
        <template v-else-if="column.key === 'id'">
          <b class="nowrap">{{ record.id }}</b>
          <div>
            <a-tooltip :title="record.https ? 'HTTP and HTTPS (certificates of the Proximity CA)' : 'Plain HTTP only: a TLS handshake is refused, browsers fall back to http://'">
              <a-tag :color="record.https ? 'green' : 'default'">{{ record.https ? 'HTTP + HTTPS' : 'HTTP' }}</a-tag>
            </a-tooltip>
          </div>
        </template>
        <template v-else-if="column.key === 'hosts'">
          <div class="mono">
            <div v-for="host in record.hosts.slice(0, 4)" :key="host">{{ host }}</div>
            <a-tooltip v-if="record.hosts.length > 4">
              <template #title><div v-for="host in record.hosts.slice(4, 40)" :key="host">{{ host }}</div></template>
              <span class="muted">… and {{ record.hosts.length - 4 }} more</span>
            </a-tooltip>
            <span v-if="!record.hosts.length" class="muted">no hosts</span>
          </div>
        </template>
        <template v-else-if="column.key === 'files'">
          <a-popover v-if="record.files.length" placement="bottom">
            <template #content>
              <div class="mono files-popover">
                <div v-for="file in record.files.slice(0, 30)" :key="file.path">
                  {{ file.path }} <span class="muted">{{ bytes(file.size) }}{{ file.status !== 200 ? ` · ${file.status}` : '' }}</span>
                </div>
                <div v-if="record.files.length > 30" class="muted">… and {{ record.files.length - 30 }} more</div>
              </div>
            </template>
            <span class="nowrap">{{ record.files.length }} file{{ record.files.length === 1 ? '' : 's' }}</span>
            <div class="muted nowrap">{{ bytes(totalSize(record.files)) }}</div>
          </a-popover>
          <span v-else class="muted">no files</span>
        </template>
        <template v-else-if="column.key === 'route'">
          <a-tooltip :title="routeHints[routeState(record)]">
            <a-tag :color="routeColors[routeState(record)]">{{ routeLabels[routeState(record)] }}</a-tag>
          </a-tooltip>
          <div v-if="record.route" class="muted nowrap">{{ record.route.id }}</div>
        </template>
        <template v-else-if="column.key === 'requests'">
          <a-tooltip :title="record.statistics.last ? `Last request ${new Date(record.statistics.last * 1000).toLocaleString()}` : 'No requests since the start'">
            <b class="num">{{ record.statistics.requests.toLocaleString('en-US') }}</b>
            <div class="muted nowrap">{{ ago(record.statistics.last) }}</div>
          </a-tooltip>
          <div v-if="record.statistics.errors" class="muted nowrap">{{ record.statistics.errors.toLocaleString('en-US') }} with 4xx/5xx</div>
          <a-tooltip v-if="record.statistics.refused" title="TLS handshakes refused because HTTPS is off: browsers that try https:// first go on with http://">
            <div class="muted nowrap">{{ record.statistics.refused.toLocaleString('en-US') }} HTTPS refused</div>
          </a-tooltip>
        </template>
        <template v-else-if="column.key === 'sent'">
          <span class="num nowrap">{{ bytes(record.statistics.bytes) }}</span>
        </template>
        <template v-else-if="column.key === 'actions'">
          <a-space v-if="canEdit()">
            <a-tooltip title="Edit"><a-button size="small" @click="open(record)"><template #icon><EditOutlined /></template></a-button></a-tooltip>
            <a-tooltip title="Reset request counters"><a-button size="small" :disabled="!record.statistics.requests && !record.statistics.refused"
              @click="clearCounters(record)"><template #icon><ClearOutlined /></template></a-button></a-tooltip>
            <a-popconfirm :title="`Delete site '${record.id}' and its route?`" @confirm="remove(record)">
              <a-button size="small" danger><template #icon><DeleteOutlined /></template></a-button>
            </a-popconfirm>
          </a-space>
        </template>
      </template>
    </a-table>
    <StaticDialog v-model:open="visible" :site="current" @saved="load" />
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import {
  ClearOutlined, ContainerOutlined, DeleteOutlined, EditOutlined, HolderOutlined, PlusOutlined, ReloadOutlined, SafetyCertificateOutlined
} from '@ant-design/icons-vue'
import { api, canEdit, id } from '../api'
import { useRowDrag } from '../rowDrag'
import { ago, bytes } from '../format'
import { rowTone } from '../states'
import { routeState, saveBlob, totalSize } from '../sites'
import StaticDialog from './StaticDialog.vue'

const columns = [
  { title: '', key: 'order', width: 44 },
  { title: 'Enabled', key: 'enabled', width: 80 },
  { title: 'ID', key: 'id' },
  { title: 'Hosts', key: 'hosts' },
  { title: 'Files', key: 'files', width: 110 },
  { title: 'Route', key: 'route', width: 160 },
  { title: 'Requests', key: 'requests', width: 160 },
  { title: 'Sent', key: 'sent', width: 100 },
  { title: '', key: 'actions', width: 140 }
]
const routeLabels = { on: 'routed', off: 'switched off', waiting: 'site is off', none: 'no route' }
const routeColors = { on: 'green', off: 'default', waiting: 'default', none: 'gold' }
const routeHints = {
  on: 'The route of the site sends its hosts here; move it in Routes to change its priority',
  off: 'The route is switched off by hand in Routes: the hosts go elsewhere',
  waiting: 'The route turns on together with the site',
  none: 'Only "*" or no hosts: point a route to this site by hand in Routes'
}
const statics = ref([])
const loading = ref(false)
const visible = ref(false)
const current = ref(null)
let timer = null

async function load(quiet) {
  loading.value = quiet !== true
  try {
    const data = await api.get('/api/statics', quiet === true)
    statics.value = data.statics
  } catch (error) {
    if (quiet !== true) message.error(error.message)
  } finally {
    loading.value = false
  }
}

function open(record) {
  current.value = record
  visible.value = true
}

async function act(action, done) {
  try {
    await action()
    if (done) message.success(done)
    await load()
  } catch (error) {
    message.error(error.message)
  }
}

function strip(record) {
  const { statistics, route, ...site } = record
  return site
}

async function downloadAuthority() {
  try {
    const { blob, name } = await api.download('/api/static/ca')
    saveBlob(blob, name)
  } catch (error) {
    message.error(error.message)
  }
}

const toggle = (record, enabled) => act(() => api.put(`/api/statics/${id(record.id)}`, { ...strip(record), enabled }))
const move = (from, to) => act(() => api.post(`/api/statics/${id(statics.value[from].id)}/move`, { delta: to - from }))
const drag = useRowDrag(canEdit, move)
const remove = (record) => act(() => api.remove(`/api/statics/${id(record.id)}`))
const clearCounters = (record) => act(() => api.remove(`/api/statics/${id(record.id)}/statistics`), 'Counters reset')

onMounted(() => {
  load()
  timer = setInterval(() => load(true), 3000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.num { font-variant-numeric: tabular-nums; }
.files-popover { max-width: 520px; max-height: 360px; overflow: auto; }
</style>
