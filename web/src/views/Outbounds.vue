<template>
  <div>
    <h2 class="pane-title"><ExportOutlined /> Outbounds</h2>
    <div class="toolbar">
      <a-dropdown v-if="canEdit()">
        <a-button type="primary"><template #icon><PlusOutlined /></template>Add outbound <DownOutlined /></a-button>
        <template #overlay>
          <a-menu @click="open(null, $event.key)">
            <a-menu-item v-for="(label, kind) in typeLabels" :key="kind"><component :is="typeIcons[kind]" /> {{ label }}</a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
      <a-button @click="load"><template #icon><ReloadOutlined /></template>Refresh</a-button>
      <span class="spacer" />
      <span class="muted">Outbound is an outgoing connection: host uplink, proxy or VPN.</span>
    </div>
    <a-table :columns="columns" :data-source="outbounds" row-key="id" size="middle" :pagination="false" :loading="loading" :custom-row="drag.customRow" :scroll="{ x: 1200 }"
      :row-class-name="(record) => rowTone(linkTone(record), record.enabled)">
      <template #bodyCell="{ column, record, index }">
        <template v-if="column.key === 'order'">
          <a-tooltip :title="canEdit() ? 'Drag to change the order' : ''" placement="right">
            <span v-bind="drag.handle(index)"><HolderOutlined /></span>
          </a-tooltip>
        </template>
        <template v-else-if="column.key === 'id'">
          <b class="nowrap">{{ record.id }}</b>
          <div class="muted nowrap" v-if="!record.autostart">manual start</div>
          <div class="muted nowrap" v-if="record.verbose"><BugOutlined /> verbose log</div>
        </template>
        <template v-else-if="column.key === 'type'">
          <a-tag :color="typeColors[record.type]"><component :is="typeIcons[record.type]" /> {{ typeLabels[record.type] }}</a-tag>
        </template>
        <template v-else-if="column.key === 'enabled'">
          <a-switch size="small" :checked="record.enabled" :disabled="!canEdit()" @change="toggle(record, $event)" />
        </template>
        <template v-else-if="column.key === 'statistics'">
          <a-tooltip :title="record.statistics ? 'Statistics is collected' : 'Statistics is off'">
            <BarChartOutlined :style="{ opacity: record.statistics ? 1 : 0.25 }" />
          </a-tooltip>
        </template>
        <template v-else-if="column.key === 'state'">
          <StateTag :status="record.status" />
          <div class="muted" v-if="record.status.latency >= 0">{{ record.status.latency }} ms</div>
        </template>
        <template v-else-if="column.key === 'details'">
          <span class="mono">{{ summary(record) }}</span>
          <div class="muted mono" v-if="record.status.address">{{ record.status.device }} · {{ record.status.address }}</div>
          <div class="muted mono" v-if="record.resolvers && record.resolvers.length">DNS {{ describeResolvers(record.resolvers, record.id) }}</div>
        </template>
        <template v-else-if="column.key === 'traffic'">
          <TrafficCell :traffic="record.traffic" :enabled="record.statistics" />
        </template>
        <template v-else-if="column.key === 'actions'">
          <a-space v-if="canEdit()">
            <a-tooltip title="Edit"><a-button size="small" @click="open(record, record.type)"><template #icon><EditOutlined /></template></a-button></a-tooltip>
            <a-tooltip title="Start"><a-button size="small" :disabled="!record.enabled || activeStates.includes(record.status.state)"
              @click="control(record, 'start')"><template #icon><PlayCircleOutlined /></template></a-button></a-tooltip>
            <a-popconfirm ok-text="Stop" ok-type="danger" :title="`Stop outbound '${record.id}'?`" :disabled="!record.enabled || record.status.state === 'stopped'" @confirm="control(record, 'stop')">
              <a-tooltip title="Stop"><a-button size="small" :disabled="!record.enabled || record.status.state === 'stopped'">
                <template #icon><PauseCircleOutlined /></template></a-button></a-tooltip>
            </a-popconfirm>
            <a-tooltip title="Restart"><a-button size="small" :disabled="!record.enabled" @click="control(record, 'restart')"><template #icon><SyncOutlined /></template></a-button></a-tooltip>
            <a-tooltip title="Connection log"><a-button size="small" @click="showLog(record)"><template #icon><FileTextOutlined /></template></a-button></a-tooltip>
            <a-popconfirm :title="`Delete outbound '${record.id}'?`" @confirm="remove(record)">
              <a-button size="small" danger><template #icon><DeleteOutlined /></template></a-button>
            </a-popconfirm>
          </a-space>
        </template>
      </template>
    </a-table>
    <OutboundDialog v-model:open="visible" :outbound="current" :kind="kind" @saved="load" />
    <a-modal v-model:open="logVisible" :title="`Connection log: ${logTitle}`" width="900px" :footer="null" destroy-on-close>
      <LogView :path="`/api/outbounds/${id(logTitle)}/log`" :file-name="`outbound-${logTitle}`" />
    </a-modal>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import {
  BarChartOutlined, BugOutlined, CloudServerOutlined, DeleteOutlined, DownOutlined, EditOutlined, ExportOutlined,
  FileTextOutlined, GlobalOutlined, HolderOutlined, LockOutlined, PauseCircleOutlined, PlayCircleOutlined,
  PlusOutlined, ReloadOutlined, SafetyCertificateOutlined, SafetyOutlined, SendOutlined, SyncOutlined, ContainerOutlined, ThunderboltOutlined, CodeOutlined
} from '@ant-design/icons-vue'
import { api, canEdit, id } from '../api'
import { useRowDrag } from '../rowDrag'
import { activeStates, typeColors, typeLabels } from '../format'
import { linkTone, rowTone } from '../states'
import { describeResolvers } from '../dns'
import { describeSites } from '../sites'
import { describeHysteria2 } from '../hysteria2'
import { describeSSH } from '../ssh'
import StateTag from '../components/StateTag.vue'
import TrafficCell from '../components/TrafficCell.vue'
import LogView from '../components/LogView.vue'
import OutboundDialog from './OutboundDialog.vue'

const typeIcons = { host: GlobalOutlined, socks5: SendOutlined, http: CloudServerOutlined, hysteria2: ThunderboltOutlined, ssh: CodeOutlined, openvpn: LockOutlined, wireguard: SafetyOutlined, amneziawg: SafetyCertificateOutlined, static: ContainerOutlined }
const columns = [
  { title: '', key: 'order', width: 44 },
  { title: 'Enabled', key: 'enabled', width: 80 },
  { title: 'ID', key: 'id' },
  { title: 'Type', key: 'type' },
  { title: '', key: 'statistics', width: 40 },
  { title: 'Status', key: 'state' },
  { title: 'Connection', key: 'details' },
  { title: 'Traffic', key: 'traffic', width: 220 },
  { title: '', key: 'actions', width: 270 }
]
const outbounds = ref([])
const loading = ref(false)
const visible = ref(false)
const current = ref(null)
const kind = ref('host')
const logVisible = ref(false)
const logTitle = ref('')
let timer = null

async function load(quiet) {
  loading.value = quiet !== true
  try {
    const data = await api.get('/api/outbounds', quiet === true)
    outbounds.value = data.outbounds
  } catch (error) {
    if (quiet !== true) message.error(error.message)
  } finally {
    loading.value = false
  }
}

function summary(record) {
  if (record.type === 'host') {
    return record.host.mode === 'interface' ? `${record.host.interface}${record.host.gateway ? ` via ${record.host.gateway}` : ''}` : 'default routing'
  } else if (record.type === 'socks5') {
    return `${record.socks5.server}:${record.socks5.port}`
  } else if (record.type === 'http') {
    return `${record.http.server}:${record.http.port}${record.http.single ? '' : ' (per protocol)'}`
  } else if (record.type === 'ssh') {
    return describeSSH(record.ssh, true)
  } else if (record.type === 'hysteria2') {
    return describeHysteria2(record.hysteria2)
  } else if (record.type === 'static') {
    return describeSites(record.static && record.static.sites)
  }
  return record.status.gateway ? `gateway ${record.status.gateway}` : record.status.device || ''
}

function open(record, type) {
  current.value = record
  kind.value = type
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
  const { status, traffic, usage, redacted, ...outbound } = record
  return outbound
}

const toggle = (record, enabled) => act(() => api.put(`/api/outbounds/${id(record.id)}`, { ...strip(record), enabled }))
const move = (from, to) => act(() => api.post(`/api/outbounds/${id(outbounds.value[from].id)}/move`, { delta: to - from }))
const drag = useRowDrag(canEdit, move)
const remove = (record) => act(() => api.remove(`/api/outbounds/${id(record.id)}`))
const controlResults = { start: 'Start requested', stop: 'Stopped', restart: 'Restart requested' }
const control = (record, action) => act(() => api.post(`/api/outbounds/${id(record.id)}/${action}`), controlResults[action])

function showLog(record) {
  logTitle.value = record.id
  logVisible.value = true
}

onMounted(() => {
  load()
  timer = setInterval(() => load(true), 3000)
})
onUnmounted(() => clearInterval(timer))
</script>
