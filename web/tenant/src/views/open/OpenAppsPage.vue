<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { NInput, NCheckbox, NModal } from 'naive-ui'
import request from '@/utils/request'
import Icon from '@/components/common/Icon.vue'
import { useConfirm } from '@/composables/useConfirm'
import { tr } from '@/i18n'

const { confirm } = useConfirm()

interface OpenApp {
  id: number
  name: string
  description: string
  app_id: string
  permissions: string[]
  status: string
  rate_limit: number
  last_used_at: string
  created_at: string
}

const loading = ref(false)
const apps = ref<OpenApp[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')

const showModal = ref(false)
const modalMode = ref<'create' | 'edit'>('create')
const saving = ref(false)
const form = reactive({
  id: 0,
  name: '',
  description: '',
  permissions: [] as string[],
  ip_whitelist: [] as string[],
  rate_limit: 60,
})

const showSecretModal = ref(false)
const newSecret = ref('')
const newAppId = ref('')

const availablePermissions = [
  'members:read', 'members:write',
  'keys:read', 'keys:write',
  'projects:read', 'projects:write',
  'models:read',
  'usage:read',
  'billing:read',
]

onMounted(() => loadApps())

async function loadApps() {
  loading.value = true
  try {
    const res = await request.get('/tenant/open/apps', {
      params: { page: page.value, page_size: pageSize.value, keyword: keyword.value },
    })
    if (res.data?.code === 0) {
      apps.value = res.data.data.list || []
      total.value = res.data.data.total || 0
    }
  } catch (e) {
    console.error(e)
  } finally {
    loading.value = false
  }
}

function openCreateModal() {
  modalMode.value = 'create'
  form.id = 0
  form.name = ''
  form.description = ''
  form.permissions = ['members:read']
  form.ip_whitelist = []
  form.rate_limit = 60
  showModal.value = true
}

function openEditModal(app: OpenApp) {
  modalMode.value = 'edit'
  form.id = app.id
  form.name = app.name
  form.description = app.description
  form.permissions = [...app.permissions]
  form.rate_limit = app.rate_limit
  showModal.value = true
}

async function handleSave() {
  if (!form.name) return
  saving.value = true
  try {
    if (modalMode.value === 'create') {
      const res = await request.post('/tenant/open/apps', {
        name: form.name,
        description: form.description,
        permissions: form.permissions,
        ip_whitelist: form.ip_whitelist,
        rate_limit: form.rate_limit,
      })
      if (res.data?.code === 0) {
        newAppId.value = res.data.data.app_id
        newSecret.value = res.data.data.app_secret
        showSecretModal.value = true
        showModal.value = false
        await loadApps()
      }
    } else {
      const res = await request.put(`/tenant/open/apps/${form.id}`, {
        name: form.name,
        description: form.description,
        permissions: form.permissions,
        rate_limit: form.rate_limit,
      })
      if (res.data?.code === 0) {
        showModal.value = false
        await loadApps()
      }
    }
  } catch (e) {
    console.error(e)
  } finally {
    saving.value = false
  }
}

async function handleDelete(id: number) {
  if (!await confirm({ message: tr('open.apps.deleteConfirm'), confirmText: tr('open.apps.deleteConfirmText'), danger: true })) return
  try {
    const res = await request.delete(`/tenant/open/apps/${id}`)
    if (res.data?.code === 0) {
      await loadApps()
    }
  } catch (e) {
    console.error(e)
  }
}

async function handleResetSecret(id: number) {
  if (!await confirm({ message: tr('open.apps.resetConfirm'), confirmText: tr('open.apps.resetConfirmText'), danger: true })) return
  try {
    const res = await request.post(`/tenant/open/apps/${id}/reset-secret`)
    if (res.data?.code === 0) {
      newSecret.value = res.data.data.app_secret
      showSecretModal.value = true
    }
  } catch (e) {
    console.error(e)
  }
}

async function handleToggleStatus(app: OpenApp) {
  const newStatus = app.status === 'active' ? 'disabled' : 'active'
  try {
    const res = await request.put(`/tenant/open/apps/${app.id}/status`, { status: newStatus })
    if (res.data?.code === 0) {
      await loadApps()
    }
  } catch (e) {
    console.error(e)
  }
}

function togglePermission(perm: string) {
  const idx = form.permissions.indexOf(perm)
  if (idx >= 0) form.permissions.splice(idx, 1)
  else form.permissions.push(perm)
}

function copyToClipboard(text: string) {
  navigator.clipboard.writeText(text)
}
</script>

<template>
  <div>
    <div class="page-header flex items-center justify-between">
      <div>
        <h1 class="page-title">{{ $t('route.openApps.title') }}</h1>
        <p class="page-description">{{ $t('open.apps.description') }}</p>
      </div>
      <button class="btn btn-primary" @click="openCreateModal">
        <Icon name="plus" size="sm" />
        {{ $t('open.apps.create') }}
      </button>
    </div>

    <!-- Search -->
    <div class="card mb-6">
      <div class="card-body">
        <div class="flex gap-3">
          <n-input v-model:value="keyword" type="text" :placeholder="$t('open.apps.searchPlaceholder')" @keydown.enter="loadApps" />
          <button class="btn btn-secondary" @click="loadApps">{{ $t('layout.filter.search') }}</button>
        </div>
      </div>
    </div>

    <!-- App List -->
    <div class="space-y-4">
      <div v-for="app in apps" :key="app.id" class="card card-hover">
        <div class="card-body">
          <div class="flex items-start justify-between">
            <div class="flex-1">
              <div class="flex items-center gap-3 mb-1">
                <h3 class="text-lg font-semibold text-ink">{{ app.name }}</h3>
                <span :class="app.status === 'active' ? 'badge-success' : 'badge-danger'" class="badge">
                  {{ app.status === 'active' ? $t('open.apps.statusEnabled') : $t('open.apps.statusDisabled') }}
                </span>
              </div>
              <p class="text-sm text-ink-3 mb-2">{{ app.description || $t('open.apps.noDescription') }}</p>
              <div class="flex items-center gap-4 text-xs text-ink-3">
                <span class="font-mono">{{ app.app_id }}</span>
                <span>{{ $t('open.apps.rateLimit', { n: app.rate_limit }) }}</span>
                <span>{{ $t('open.apps.createdAt', { time: app.created_at }) }}</span>
              </div>
              <div class="flex flex-wrap gap-1 mt-2">
                <span v-for="p in app.permissions" :key="p" class="badge badge-primary text-xs">{{ p }}</span>
              </div>
            </div>
            <div class="flex items-center gap-2 ml-4">
              <button class="btn btn-ghost btn-sm" @click="handleToggleStatus(app)">
                {{ app.status === 'active' ? $t('open.apps.disable') : $t('open.apps.enable') }}
              </button>
              <button class="btn btn-ghost btn-sm" @click="openEditModal(app)">{{ $t('open.apps.edit') }}</button>
              <button class="btn btn-ghost btn-sm" @click="handleResetSecret(app.id)">{{ $t('open.apps.resetSecret') }}</button>
              <button class="btn btn-ghost btn-sm text-red-600 hover:text-red-700" @click="handleDelete(app.id)">{{ $t('open.apps.delete') }}</button>
            </div>
          </div>
        </div>
      </div>

      <!-- Empty -->
      <div v-if="!loading && apps.length === 0" class="empty-state">
        <div class="empty-state-icon">
          <Icon name="cog" size="xl" />
        </div>
        <h3 class="empty-state-title">{{ $t('open.apps.emptyTitle') }}</h3>
        <p class="empty-state-description">{{ $t('open.apps.emptyDesc') }}</p>
      </div>
    </div>

    <!-- Create/Edit Modal -->
    <n-modal
      v-model:show="showModal"
      preset="card"
      :title="modalMode === 'create' ? $t('open.apps.createTitle') : $t('open.apps.editTitle')"
      :style="{ width: '600px' }"
      :bordered="false"
    >
      <div class="space-y-4">
        <div>
          <label class="input-label">{{ $t('open.apps.nameLabel') }}</label>
          <n-input v-model:value="form.name" type="text" :placeholder="$t('open.apps.namePlaceholder')" />
        </div>
        <div>
          <label class="input-label">{{ $t('open.apps.descriptionLabel') }}</label>
          <n-input v-model:value="form.description" type="textarea" :rows="3" :placeholder="$t('open.apps.descriptionPlaceholder')" />
        </div>
        <div>
          <label class="input-label">{{ $t('open.apps.permissionsLabel') }}</label>
          <div class="grid grid-cols-2 gap-2">
            <label v-for="perm in availablePermissions" :key="perm" class="flex items-center gap-2 cursor-pointer">
              <n-checkbox :checked="form.permissions.includes(perm)" @update:checked="togglePermission(perm)" />
              <span class="text-sm">{{ perm }}</span>
            </label>
          </div>
        </div>
        <div>
          <label class="input-label">{{ $t('open.apps.rateLimitLabel') }}</label>
          <n-input
            :value="String(form.rate_limit)"
            type="number"
            min="1"
            max="10000"
            @update:value="(v: string | null) => { form.rate_limit = Number(v) }"
          />
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" @click="showModal = false">{{ $t('common.action.cancel') }}</button>
          <button class="btn btn-primary" :disabled="saving" @click="handleSave">
            <div v-if="saving" class="spinner h-4 w-4 border-white"></div>
            {{ saving ? $t('finance.common.saving') : $t('finance.common.save') }}
          </button>
        </div>
      </template>
    </n-modal>

    <!-- Secret Display Modal -->
    <n-modal
      v-model:show="showSecretModal"
      preset="card"
      :title="$t('open.apps.secretTitle')"
      :style="{ width: '600px' }"
      :bordered="false"
    >
      <div class="rounded-xl bg-amber-50 border border-amber-200 p-4 mb-4">
        <p class="text-sm text-amber-800 font-medium">{{ $t('open.apps.secretWarning') }}</p>
      </div>
      <div v-if="newAppId" class="mb-3">
        <label class="input-label">{{ $t('open.apps.appIdLabel') }}</label>
        <div class="flex items-center gap-2">
          <code class="code-block flex-1 text-sm">{{ newAppId }}</code>
          <button class="btn btn-ghost btn-sm" :aria-label="$t('open.apps.copyAppIdAria')" @click="copyToClipboard(newAppId)">
            <Icon name="copy" size="sm" />
          </button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ $t('open.apps.appSecretLabel') }}</label>
        <div class="flex items-center gap-2">
          <code class="code-block flex-1 text-sm break-all">{{ newSecret }}</code>
          <button class="btn btn-ghost btn-sm" :aria-label="$t('open.apps.copyAppSecretAria')" @click="copyToClipboard(newSecret)">
            <Icon name="copy" size="sm" />
          </button>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button class="btn btn-primary" @click="showSecretModal = false">{{ $t('open.apps.savedClose') }}</button>
        </div>
      </template>
    </n-modal>
  </div>
</template>
