<template>
  <div>
    <a-alert type="info" show-icon style="margin-bottom: 12px">
      <template #message>
        Proximity answers the hosts below itself, as a web server: add a route with these domains and this outbound as the
        target. HTTP and HTTPS work on any port; HTTPS uses certificates of the Proximity CA, so a client must trust it once.
      </template>
      <template #action>
        <a-button size="small" @click="downloadAuthority"><template #icon><SafetyCertificateOutlined /></template>CA certificate</a-button>
      </template>
    </a-alert>
    <a-card v-for="(site, index) in options.sites" :key="index" size="small" style="margin-bottom: 12px">
      <template #title>Site {{ index + 1 }}</template>
      <template #extra>
        <a-popconfirm title="Remove this site?" @confirm="options.sites.splice(index, 1)">
          <a-button size="small" danger type="text"><template #icon><DeleteOutlined /></template></a-button>
        </a-popconfirm>
      </template>
      <a-form-item label="Hosts" :validate-status="checked && problems[index] ? 'error' : ''" :help="(checked && problems[index]) || undefined"
        extra="example.com, *.example.com (its subdomains), * (any host). Enter or comma adds a host">
        <a-select :value="site.hosts" mode="tags" :token-separators="[',', ' ']" :open="false" placeholder="example.com"
          @change="site.hosts = normalizeHosts($event)" />
      </a-form-item>
      <a-table :data-source="site.files" :columns="columns" :pagination="site.files.length > 10 ? { pageSize: 10, size: 'small' } : false"
        size="small" :row-key="(record) => site.files.indexOf(record)" :locale="{ emptyText: 'No files: every path answers 404' }">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'path'">
            <a-input size="small" :value="record.path" class="mono" @change="record.path = $event.target.value" @blur="renamed(site, record)" />
          </template>
          <template v-else-if="column.key === 'type'">
            <a-input size="small" v-model:value="record.type" placeholder="by extension" />
          </template>
          <template v-else-if="column.key === 'status'">
            <a-input-number size="small" v-model:value="record.status" :min="100" :max="599" style="width: 100%" />
          </template>
          <template v-else-if="column.key === 'size'">
            <span class="nowrap">{{ bytes(record.size) }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-space :size="4">
              <a-tooltip title="Edit as text"><a-button size="small" @click="editFile(site, record)"><template #icon><EditOutlined /></template></a-button></a-tooltip>
              <a-tooltip title="Download"><a-button size="small" @click="downloadFile(record)"><template #icon><DownloadOutlined /></template></a-button></a-tooltip>
              <a-tooltip title="Remove"><a-button size="small" danger @click="removeFile(site, record)"><template #icon><DeleteOutlined /></template></a-button></a-tooltip>
            </a-space>
          </template>
        </template>
      </a-table>
      <a-space wrap style="margin-top: 8px">
        <a-button size="small" @click="editFile(site, null)"><template #icon><FileAddOutlined /></template>New text file</a-button>
        <a-tooltip title="Folder of the site where uploaded files and folders go; empty: the root">
          <a-input size="small" v-model:value="site.folder" class="mono" placeholder="/" style="width: 240px">
            <template #addonBefore>Upload to</template>
          </a-input>
        </a-tooltip>
        <a-upload :before-upload="(file) => uploadFile(site, file)" :show-upload-list="false" multiple>
          <a-button size="small" :loading="uploading > 0"><template #icon><UploadOutlined /></template>Upload files</a-button>
        </a-upload>
        <a-upload :before-upload="(file) => uploadFile(site, file)" :show-upload-list="false" directory>
          <a-button size="small" :loading="uploading > 0"><template #icon><FolderOpenOutlined /></template>Upload folder</a-button>
        </a-upload>
      </a-space>
    </a-card>
    <a-button type="dashed" block @click="addSite"><template #icon><PlusOutlined /></template>Add site</a-button>
    <a-modal :open="editor.open" :title="editor.original ? `Edit '${editor.original}'` : 'New text file'" width="760px" ok-text="Apply"
      :confirm-loading="editor.busy" destroy-on-close @ok="applyFile" @cancel="editor.open = false">
      <a-form layout="vertical">
        <a-row :gutter="12">
          <a-col :span="12">
            <a-form-item label="Path" :validate-status="editor.problem ? 'error' : ''" :help="editor.problem || undefined" extra="/ is the main page; * answers any other path">
              <a-input v-model:value="editor.path" class="mono" placeholder="/index.html" />
            </a-form-item>
          </a-col>
          <a-col :span="7"><a-form-item label="Content type"><a-input v-model:value="editor.type" placeholder="by extension" /></a-form-item></a-col>
          <a-col :span="5"><a-form-item label="Status"><a-input-number v-model:value="editor.status" :min="100" :max="599" style="width: 100%" /></a-form-item></a-col>
        </a-row>
        <a-textarea v-model:value="editor.text" class="mono" :auto-size="{ minRows: 12, maxRows: 24 }" spellcheck="false" placeholder="<!doctype html>&#10;<h1>Hello</h1>" />
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import {
  DeleteOutlined, DownloadOutlined, EditOutlined, FileAddOutlined, FolderOpenOutlined, PlusOutlined,
  SafetyCertificateOutlined, UploadOutlined
} from '@ant-design/icons-vue'
import { api } from '../api'
import { bytes } from '../format'
import { anyPath, isText, normalizeHosts, normalizePath, putFile, siteProblem, sortFiles, uploadPath } from '../sites'

const props = defineProps({ options: { type: Object, required: true } })

const maxText = 1 << 20
const columns = [
  { title: 'Path', key: 'path' },
  { title: 'Content type', key: 'type', width: 170 },
  { title: 'Status', key: 'status', width: 90 },
  { title: 'Size', key: 'size', width: 90 },
  { title: '', key: 'actions', width: 110 }
]
const uploading = ref(0)
const checked = ref(false)
const editor = reactive({ open: false, busy: false, site: null, original: '', path: '', type: '', status: 200, text: '', problem: '' })
const problems = computed(() => props.options.sites.map((site, index, sites) => siteProblem(site, index, sites)))

// NOTE: A new site starts without hosts; its problem is shown once Save is pressed, not at once.
defineExpose({
  problem: () => {
    checked.value = true
    return problems.value.find(Boolean) || ''
  }
})

function addSite() {
  props.options.sites.push({ hosts: [], files: [] })
}

function save(blob, name) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  URL.revokeObjectURL(link.href)
}

async function downloadAuthority() {
  try {
    const { blob, name } = await api.download('/api/static/ca')
    save(blob, name)
  } catch (error) {
    message.error(error.message)
  }
}

async function downloadFile(file) {
  try {
    const { blob } = await api.download(`/api/static/files/${file.hash}`)
    save(blob, file.path === anyPath || file.path.endsWith('/') ? 'index.html' : file.path.split('/').pop())
  } catch (error) {
    message.error(error.message)
  }
}

function uploadFile(site, file) {
  uploading.value++
  api.upload('/api/static/files', file).then((stored) => {
    const path = uploadPath(file, site.folder)
    const previous = site.files.find((item) => item.path === path)
    site.files = putFile(site.files, { path, type: previous ? previous.type : '', status: previous ? previous.status : 200, hash: stored.hash, size: stored.size })
  }).catch((error) => {
    message.error(`${file.name}: ${error.message}`)
  }).finally(() => {
    uploading.value--
  })
  return false
}

function renamed(site, file) {
  file.path = normalizePath(file.path)
  site.files = sortFiles(site.files)
}

function removeFile(site, file) {
  site.files = site.files.filter((item) => item !== file)
}

async function editFile(site, file) {
  Object.assign(editor, { site, original: file ? file.path : '', path: file ? file.path : '/', type: file ? file.type : '', status: file ? file.status : 200, text: '', problem: '' })
  if (file) {
    if (file.size > maxText) {
      message.warning('The file is too large to edit here: download it, change it and upload it again')
      return
    }
    try {
      const { blob } = await api.download(`/api/static/files/${file.hash}`)
      const buffer = await blob.arrayBuffer()
      if (!isText(buffer)) {
        message.warning('The file is not text: upload a new version instead')
        return
      }
      editor.text = new TextDecoder().decode(buffer)
    } catch (error) {
      message.error(error.message)
      return
    }
  }
  editor.open = true
}

async function applyFile() {
  const path = normalizePath(editor.path)
  const site = editor.site
  if (!path || (path !== anyPath && !path.startsWith('/'))) {
    editor.problem = 'Enter a path starting with /, or *'
    return
  } else if (path !== editor.original && site.files.some((item) => item.path === path)) {
    editor.problem = `Path '${path}' already exists`
    return
  }
  editor.busy = true
  try {
    const stored = await api.upload('/api/static/files', new Blob([editor.text]))
    const files = site.files.filter((item) => item.path !== editor.original)
    site.files = putFile(files, { path, type: editor.type.trim(), status: editor.status || 200, hash: stored.hash, size: stored.size })
    editor.open = false
  } catch (error) {
    message.error(error.message)
  } finally {
    editor.busy = false
  }
}
</script>
