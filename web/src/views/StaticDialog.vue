<template>
  <a-modal :open="open" :title="title" width="880px" :confirm-loading="busy" ok-text="Save" destroy-on-close
    @ok="save" @cancel="$emit('update:open', false)">
    <a-form layout="vertical">
      <a-row :gutter="16">
        <a-col :span="12">
          <a-form-item label="ID" extra="Name of the site and of its route target; allocated automatically when empty">
            <a-input v-model:value="form.id" :placeholder="site ? site.id : 'Site N'" />
          </a-form-item>
        </a-col>
        <a-col :span="4"><a-form-item label="Enabled"><a-switch v-model:checked="form.enabled" /></a-form-item></a-col>
        <a-col :span="8">
          <a-form-item label="HTTPS" extra="Off: plain HTTP only, a TLS handshake is refused">
            <a-switch v-model:checked="form.https" />
          </a-form-item>
        </a-col>
      </a-row>
      <a-alert v-if="form.https" type="info" show-icon style="margin-bottom: 12px">
        <template #message>
          HTTPS uses certificates of the Proximity CA: a browser trusts them only after the CA certificate is installed.
        </template>
        <template #action>
          <a-button size="small" @click="downloadAuthority"><template #icon><SafetyCertificateOutlined /></template>CA certificate</a-button>
        </template>
      </a-alert>
      <a-form-item label="Hosts" :validate-status="problem ? 'error' : ''" :help="problem || undefined"
        extra="example.com, *.example.com (its subdomains), * (any host without a site of its own). Enter or comma adds a host. A route with these hosts is added at the top of Routes">
        <a-select :value="form.hosts" mode="tags" :token-separators="[',', ' ']" :open="false" placeholder="example.com"
          @change="form.hosts = normalizeHosts($event)" />
      </a-form-item>
      <a-table :data-source="form.files" :columns="columns" :pagination="form.files.length > 10 ? { pageSize: 10, size: 'small' } : false"
        size="small" :row-key="(record) => form.files.indexOf(record)" :locale="{ emptyText: 'No files: every path answers 404' }">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'path'">
            <a-input size="small" :value="record.path" class="mono" @change="record.path = $event.target.value" @blur="renamed(record)" />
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
              <a-tooltip title="Edit as text"><a-button size="small" @click="editFile(record)"><template #icon><EditOutlined /></template></a-button></a-tooltip>
              <a-tooltip title="Download"><a-button size="small" @click="downloadFile(record)"><template #icon><DownloadOutlined /></template></a-button></a-tooltip>
              <a-tooltip title="Remove"><a-button size="small" danger @click="removeFile(record)"><template #icon><DeleteOutlined /></template></a-button></a-tooltip>
            </a-space>
          </template>
        </template>
      </a-table>
      <a-space wrap style="margin-top: 8px">
        <a-button size="small" @click="editFile(null)"><template #icon><FileAddOutlined /></template>New text file</a-button>
        <a-tooltip title="Folder of the site where uploaded files and folders go; empty: the root">
          <a-input size="small" v-model:value="form.folder" class="mono" placeholder="/" style="width: 240px">
            <template #addonBefore>Upload to</template>
          </a-input>
        </a-tooltip>
        <a-upload :before-upload="uploadFile" :show-upload-list="false" multiple>
          <a-button size="small" :loading="uploading > 0"><template #icon><UploadOutlined /></template>Upload files</a-button>
        </a-upload>
        <a-upload :before-upload="uploadFile" :show-upload-list="false" directory>
          <a-button size="small" :loading="uploading > 0"><template #icon><FolderOpenOutlined /></template>Upload folder</a-button>
        </a-upload>
      </a-space>
    </a-form>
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
  </a-modal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import {
  DeleteOutlined, DownloadOutlined, EditOutlined, FileAddOutlined, FolderOpenOutlined, SafetyCertificateOutlined, UploadOutlined
} from '@ant-design/icons-vue'
import { api, id } from '../api'
import { bytes } from '../format'
import { anyPath, isText, normalizeHosts, normalizePath, putFile, saveBlob, siteProblem, sortFiles, uploadPath } from '../sites'

const props = defineProps({ open: Boolean, site: { type: Object, default: null } })
const emit = defineEmits(['update:open', 'saved'])

const maxText = 1 << 20
const columns = [
  { title: 'Path', key: 'path' },
  { title: 'Content type', key: 'type', width: 170 },
  { title: 'Status', key: 'status', width: 90 },
  { title: 'Size', key: 'size', width: 90 },
  { title: '', key: 'actions', width: 110 }
]
const busy = ref(false)
const uploading = ref(0)
const form = reactive({ id: '', enabled: true, https: false, hosts: [], files: [], folder: '' })
const editor = reactive({ open: false, busy: false, original: '', path: '', type: '', status: 200, text: '', problem: '' })
const title = computed(() => props.site ? `Edit site '${props.site.id}'` : 'Add static site')
const problem = computed(() => siteProblem(form))

watch(() => props.open, (value) => {
  if (!value) return
  const site = props.site
  Object.assign(form, {
    id: site ? site.id : '', enabled: site ? site.enabled : true, https: site ? site.https : false, folder: '',
    hosts: site ? [...site.hosts] : [], files: site ? site.files.map((file) => ({ ...file })) : []
  })
})

async function downloadAuthority() {
  try {
    const { blob, name } = await api.download('/api/static/ca')
    saveBlob(blob, name)
  } catch (error) {
    message.error(error.message)
  }
}

async function downloadFile(file) {
  try {
    const { blob } = await api.download(`/api/static/files/${file.hash}`)
    saveBlob(blob, file.path === anyPath || file.path.endsWith('/') ? 'index.html' : file.path.split('/').pop())
  } catch (error) {
    message.error(error.message)
  }
}

function uploadFile(file) {
  uploading.value++
  api.upload('/api/static/files', file).then((stored) => {
    const path = uploadPath(file, form.folder)
    const previous = form.files.find((item) => item.path === path)
    form.files = putFile(form.files, { path, type: previous ? previous.type : '', status: previous ? previous.status : 200, hash: stored.hash, size: stored.size })
  }).catch((error) => {
    message.error(`${file.name}: ${error.message}`)
  }).finally(() => {
    uploading.value--
  })
  return false
}

function renamed(file) {
  file.path = normalizePath(file.path)
  form.files = sortFiles(form.files)
}

function removeFile(file) {
  form.files = form.files.filter((item) => item !== file)
}

async function editFile(file) {
  Object.assign(editor, { original: file ? file.path : '', path: file ? file.path : '/', type: file ? file.type : '', status: file ? file.status : 200, text: '', problem: '' })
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
  if (!path || (path !== anyPath && !path.startsWith('/'))) {
    editor.problem = 'Enter a path starting with /, or *'
    return
  } else if (path !== editor.original && form.files.some((item) => item.path === path)) {
    editor.problem = `Path '${path}' already exists`
    return
  }
  editor.busy = true
  try {
    const stored = await api.upload('/api/static/files', new Blob([editor.text]))
    const files = form.files.filter((item) => item.path !== editor.original)
    form.files = putFile(files, { path, type: editor.type.trim(), status: editor.status || 200, hash: stored.hash, size: stored.size })
    editor.open = false
  } catch (error) {
    message.error(error.message)
  } finally {
    editor.busy = false
  }
}

async function save() {
  if (problem.value) {
    message.error(problem.value)
    return
  }
  const body = {
    id: form.id.trim(), enabled: form.enabled, https: form.https, hosts: form.hosts,
    files: form.files.map(({ path, type, status, hash, size }) => ({ path, type, status, hash, size }))
  }
  busy.value = true
  try {
    if (props.site) {
      await api.put(`/api/statics/${id(props.site.id)}`, body)
    } else {
      await api.post('/api/statics', body)
    }
    message.success('Saved')
    emit('update:open', false)
    emit('saved')
  } catch (error) {
    message.error(error.message)
  } finally {
    busy.value = false
  }
}
</script>
