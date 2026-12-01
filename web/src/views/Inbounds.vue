<template>
  <div>
    <h2 class="pane-title"><ImportOutlined /> Inbounds</h2>
    <div class="toolbar">
      <a-dropdown v-if="canEdit()">
        <a-button type="primary"><template #icon><PlusOutlined /></template>Add inbound <DownOutlined /></a-button>
        <template #overlay>
          <a-menu @click="open(null, $event.key)">
            <a-menu-item v-for="(label, kind) in inboundLabels" :key="kind"><component :is="typeIcons[kind]" /> {{ label }} Inbound</a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
      <a-button @click="load"><template #icon><ReloadOutlined /></template>Refresh</a-button>
      <span class="spacer" />
      <span class="muted">Inbound is an incoming connection point: clients connect to ports {{ ports[0] }}…{{ ports[1] }} and their traffic goes to the selected outbound.</span>
    </div>
    <a-table :columns="columns" :data-source="inbounds" row-key="id" size="middle" :pagination="false" :loading="loading" :custom-row="drag.customRow" :scroll="{ x: 1200 }"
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
          <a-tag :color="inboundColors[record.type]"><component :is="typeIcons[record.type]" /> {{ inboundLabels[record.type] }}</a-tag>
        </template>
        <template v-else-if="column.key === 'enabled'">
          <a-switch size="small" :checked="record.enabled" :disabled="!canEdit()" @change="toggle(record, $event)" />
        </template>
        <template v-else-if="column.key === 'statistics'">
          <a-tooltip :title="record.statistics ? 'Statistics is collected' : 'Statistics is off'">
            <BarChartOutlined :style="{ opacity: record.statistics ? 1 : 0.25 }" />
          </a-tooltip>
        </template>
        <template v-else-if="column.key === 'port'">
          <span class="nowrap"><span class="mono">{{ record.port }}</span>
            <span class="muted"> / {{ record.type === 'openvpn' ? record.openvpn.protocol : record.socks5.udp ? 'tcp+udp' : 'tcp' }}</span></span>
        </template>
        <template v-else-if="column.key === 'outbound'">
          <a-tag :color="viaColor(record.outbound)">{{ viaLabel(record.outbound) }}</a-tag>
        </template>
        <template v-else-if="column.key === 'state'">
          <StateTag :status="record.status" />
          <a-tooltip v-if="record.type === 'openvpn' && record.status.state === 'up'">
            <template #title>
              <div v-if="!record.status.clients.length">No clients are connected</div>
              <div v-for="client in record.status.clients" :key="client.address">{{ client.name }} · {{ client.virtual }} · {{ client.address }}</div>
            </template>
            <div class="muted nowrap"><TeamOutlined /> {{ record.status.clients.length }} connected</div>
          </a-tooltip>
          <div class="muted nowrap" v-else-if="record.statistics && record.status.state === 'up'"><SwapOutlined /> {{ record.traffic.connections }} connections</div>
        </template>
        <template v-else-if="column.key === 'access'">
          <a-tag v-if="record.anonymous" color="gold">anonymous</a-tag>
          <span class="muted nowrap">{{ record.users.filter((user) => user.enabled).length }} of {{ record.users.length }} users</span>
        </template>
        <template v-else-if="column.key === 'traffic'">
          <TrafficCell :traffic="record.traffic" :enabled="record.statistics" />
        </template>
        <template v-else-if="column.key === 'actions'">
          <a-space v-if="canEdit()">
            <a-tooltip title="Edit"><a-button size="small" @click="open(record, record.type)"><template #icon><EditOutlined /></template></a-button></a-tooltip>
            <a-tooltip title="Start"><a-button size="small" :disabled="!record.enabled || activeStates.includes(record.status.state)"
              @click="control(record, 'start')"><template #icon><PlayCircleOutlined /></template></a-button></a-tooltip>
            <a-popconfirm ok-text="Stop" ok-type="danger" :title="`Stop inbound '${record.id}'?`" :disabled="!record.enabled || record.status.state === 'stopped'" @confirm="control(record, 'stop')">
              <a-tooltip title="Stop"><a-button size="small" :disabled="!record.enabled || record.status.state === 'stopped'">
                <template #icon><PauseCircleOutlined /></template></a-button></a-tooltip>
            </a-popconfirm>
            <a-tooltip title="Restart"><a-button size="small" :disabled="!record.enabled" @click="control(record, 'restart')"><template #icon><SyncOutlined /></template></a-button></a-tooltip>
            <a-tooltip title="Inbound log"><a-button size="small" @click="showLog(record)"><template #icon><FileTextOutlined /></template></a-button></a-tooltip>
            <a-popconfirm :title="`Delete inbound '${record.id}'?`" @confirm="remove(record)">
              <a-button size="small" danger><template #icon><DeleteOutlined /></template></a-button>
            </a-popconfirm>
          </a-space>
        </template>
      </template>
    </a-table>
    <InboundDialog v-model:open="visible" :inbound="current" :kind="kind" :outbounds="outbounds" :ports="ports" @saved="load" />
    <a-modal v-model:open="logVisible" :title="`Inbound log: ${logTitle}`" width="900px" :footer="null" destroy-on-close>
      <LogView :path="`/api/inbounds/${id(logTitle)}/log`" :file-name="`inbound-${logTitle}`" />
    </a-modal>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import {
  BarChartOutlined, BugOutlined, DeleteOutlined, DownOutlined, EditOutlined,
  FileTextOutlined, HolderOutlined, ImportOutlined, LockOutlined, PauseCircleOutlined, PlayCircleOutlined,
  PlusOutlined, ReloadOutlined, SendOutlined, SwapOutlined, SyncOutlined, TeamOutlined
} from '@ant-design/icons-vue'
import { api, canEdit, id } from '../api'
import { useRowDrag } from '../rowDrag'
import { activeStates, inboundColors, inboundLabels } from '../format'
import { linkTone, rowTone } from '../states'
import StateTag from '../components/StateTag.vue'
import TrafficCell from '../components/TrafficCell.vue'
import LogView from '../components/LogView.vue'
import InboundDialog from './InboundDialog.vue'

const typeIcons = { socks5: SendOutlined, openvpn: LockOutlined }
const columns = [
  { title: '', key: 'order', width: 44 },
  { title: 'Enabled', key: 'enabled', width: 80 },
  { title: 'ID', key: 'id' },
  { title: 'Type', key: 'type' },
  { title: '', key: 'statistics', width: 40 },
  { title: 'Port', key: 'port' },
  { title: 'Outbound', key: 'outbound' },
  { title: 'Status', key: 'state' },
  { title: 'Access', key: 'access' },
  { title: 'Traffic', key: 'traffic', width: 220 },
  { title: '', key: 'actions', width: 270 }
]
const inbounds = ref([])
const outbounds = ref([])
const ports = ref([7800, 7898])
const loading = ref(false)
const visible = ref(false)
const current = ref(null)
const kind = ref('socks5')
const logVisible = ref(false)
const logTitle = ref('')
let timer = null

async function load(quiet) {
  loading.value = quiet !== true
  try {
    const data = await api.get('/api/inbounds', quiet === true)
    inbounds.value = data.inbounds
    ports.value = data.ports
    if (quiet !== true) {
      outbounds.value = (await api.get('/api/targets', true)).filter((item) => item.kind === 'outbound')
    }
  } catch (error) {
    if (quiet !== true) message.error(error.message)
  } finally {
    loading.value = false
  }
}

const viaLabel = (value) => value === '@host' ? 'Host' : value === '@router' ? 'Router' : value
const viaColor = (value) => value === '@host' ? 'blue' : value === '@router' ? 'green' : 'cyan'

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
  const { status, traffic, redacted, ...inbound } = record
  return inbound
}

const toggle = (record, enabled) => act(() => api.put(`/api/inbounds/${id(record.id)}`, { ...strip(record), enabled }))
const move = (from, to) => act(() => api.post(`/api/inbounds/${id(inbounds.value[from].id)}/move`, { delta: to - from }))
const drag = useRowDrag(canEdit, move)
const remove = (record) => act(() => api.remove(`/api/inbounds/${id(record.id)}`))
const controlResults = { start: 'Start requested', stop: 'Stopped', restart: 'Restart requested' }
const control = (record, action) => act(() => api.post(`/api/inbounds/${id(record.id)}/${action}`), controlResults[action])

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
