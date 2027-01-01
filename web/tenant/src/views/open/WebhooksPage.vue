<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { NInput, NModal } from 'naive-ui'
import request from '@/utils/request'
import Icon from '@/components/common/Icon.vue'
import { useConfirm } from '@/composables/useConfirm'
import { tr } from '@/i18n'

const { confirm } = useConfirm()

interface WebhookConfig {
  id: number
  name: string
  url: string
  events: string[]
  is_active: boolean
  consecutive_failures: number
  max_consecutive_failures: number
  last_delivery_at: string
  created_at: string
}

interface DeliveryLog {
  id: number
  event_id: number
  event_type: string
  attempt: number
  response_status: number
  response_time_ms: number
  error_message: string
  created_at: string
}

const loading = ref(false)
const configs = ref<WebhookConfig[]>([])

const showModal = ref(false)
const modalMode = ref<'create' | 'edit'>('create')
const saving = ref(false)
const form = reactive({
  id: 0,
  name: '',
  url: '',
  events: [] as string[],
  max_consecutive_failures: 10,
})

const showSecretModal = ref(false)
const newSecretKey = ref('')

const showLogsModal = ref(false)
const logs = ref<DeliveryLog[]>([])
const logsLoading = ref(false)
const logsConfigId = ref(0)
const logsPage = ref(1)
const logsPageSize = 20
const logsTotal = ref(0)
const logsStatusFilter = ref('')

const logsTotalPages = computed(() => Math.max(1, Math.ceil(logsTotal.value / logsPageSize)))

const availableEvents = [
  'wallet.low_balance',
]

const showPayloadGuide = ref(false)

onMounted(() => loadConfigs())

async function loadConfigs() {
  loading.value = true
  try {
    const res = await request.get('/tenant/open/webhooks')
    if (res.data?.code === 0) {
      configs.value = res.data.data.list || []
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
  form.url = ''
  form.events = ['wallet.low_balance']
  form.max_consecutive_failures = 10
  showModal.value = true
}

function openEditModal(cfg: WebhookConfig) {
  modalMode.value = 'edit'
  form.id = cfg.id
  form.name = cfg.name
  form.url = cfg.url
  form.events = [...cfg.events]
  form.max_consecutive_failures = cfg.max_consecutive_failures
  showModal.value = true
}

async function handleSave() {
  if (!form.name || !form.url || form.events.length === 0) return
  saving.value = true
  try {
    if (modalMode.value === 'create') {
      const res = await request.post('/tenant/open/webhooks', {
        name: form.name,
        url: form.url,
        events: form.events,
        max_consecutive_failures: form.max_consecutive_failures,
      })
      if (res.data?.code === 0) {
        newSecretKey.value = res.data.data.secret_key
        showSecretModal.value = true
        showModal.value = false
        await loadConfigs()
      }
    } else {
      const res = await request.put(`/tenant/open/webhooks/${form.id}`, {
        name: form.name,
        url: form.url,
        events: form.events,
        max_consecutive_failures: form.max_consecutive_failures,
      })
      if (res.data?.code === 0) {
        showModal.value = false
        await loadConfigs()
      }
    }
  } catch (e) {
    console.error(e)
  } finally {
    saving.value = false
  }
}

async function handleDelete(id: number) {
  if (!await confirm({ message: tr('open.webhooks.deleteConfirm'), confirmText: tr('open.webhooks.deleteConfirmText'), danger: true })) return
  try {
    const res = await request.delete(`/tenant/open/webhooks/${id}`)
    if (res.data?.code === 0) await loadConfigs()
  } catch (e) {
    console.error(e)
  }
}

async function handleToggle(cfg: WebhookConfig) {
  try {
    const res = await request.put(`/tenant/open/webhooks/${cfg.id}`, {
      is_active: !cfg.is_active,
    })
    if (res.data?.code === 0) await loadConfigs()
  } catch (e) {
    console.error(e)
  }
}

async function loadLogs(configId: number) {
  logsConfigId.value = configId
  logsPage.value = 1
  logsStatusFilter.value = ''
  showLogsModal.value = true
  await fetchLogs()
}

async function fetchLogs() {
  logsLoading.value = true
  try {
    const params: Record<string, string | number> = {
      page: logsPage.value,
      page_size: logsPageSize,
    }
    if (logsStatusFilter.value) {
      params.status = logsStatusFilter.value
    }
    const res = await request.get(`/tenant/open/webhooks/${logsConfigId.value}/logs`, { params })
    if (res.data?.code === 0) {
      logs.value = res.data.data.list || []
      logsTotal.value = res.data.data.total || 0
    }
  } catch (e) {
    console.error(e)
  } finally {
    logsLoading.value = false
  }
}

function setLogsFilter(status: string) {
  logsStatusFilter.value = status
  logsPage.value = 1
  fetchLogs()
}

function goToLogsPage(page: number) {
  if (page < 1 || page > logsTotalPages.value) return
  logsPage.value = page
  fetchLogs()
}

async function handleRetry(eventId: number) {
  try {
    const res = await request.post(`/tenant/open/webhooks/events/${eventId}/retry`)
    if (res.data?.code === 0) await fetchLogs()
  } catch (e) {
    console.error(e)
  }
}

function copyToClipboard(text: string) {
  navigator.clipboard.writeText(text)
}

function isLogSuccess(log: DeliveryLog) {
  return log.response_status >= 200 && log.response_status < 300
}

function formatStatus(status: number) {
  if (!status) return '---'
  return String(status)
}
</script>

<template>
  <div>
    <div class="page-header flex items-center justify-between">
      <div>
        <h1 class="page-title">{{ $t('open.webhooks.title') }}</h1>
        <p class="page-description">{{ $t('open.webhooks.description') }}</p>
      </div>
      <button class="btn btn-primary" @click="openCreateModal">
        <Icon name="plus" size="sm" />
        {{ $t('open.webhooks.create') }}
      </button>
    </div>

    <!-- Config List -->
    <div class="space-y-4">
      <div v-for="cfg in configs" :key="cfg.id" class="card card-hover">
        <div class="card-body">
          <div class="flex items-start justify-between">
            <div class="flex-1">
              <div class="flex items-center gap-3 mb-1">
                <h3 class="text-lg font-semibold text-ink">{{ cfg.name }}</h3>
                <span :class="cfg.is_active ? 'badge-success' : 'badge-danger'" class="badge">
                  {{ cfg.is_active ? $t('open.webhooks.statusEnabled') : $t('open.webhooks.statusDisabled') }}
                </span>
                <span v-if="cfg.consecutive_failures > 0" class="badge badge-warning">
                  {{ $t('open.webhooks.consecutiveFailures', { n: cfg.consecutive_failures }) }}
                </span>
              </div>
              <p class="text-sm text-ink-3 mb-2 font-mono">{{ cfg.url }}</p>
              <div class="flex flex-wrap gap-1 mb-2">
                <span v-for="evt in cfg.events" :key="evt" class="badge badge-primary text-xs">{{ evt }}</span>
              </div>
              <div class="text-xs text-ink-3">
                <span v-if="cfg.last_delivery_at">{{ $t('open.webhooks.lastDelivery', { time: cfg.last_delivery_at }) }}</span>
                <span v-else>{{ $t('open.webhooks.notDelivered') }}</span>
                <span class="ml-3">{{ $t('open.webhooks.maxFailures', { n: cfg.max_consecutive_failures }) }}</span>
              </div>
            </div>
            <div class="flex items-center gap-2 ml-4">
              <button class="btn btn-ghost btn-sm" @click="loadLogs(cfg.id)">{{ $t('open.webhooks.deliveryLogs') }}</button>
              <button class="btn btn-ghost btn-sm" @click="handleToggle(cfg)">
                {{ cfg.is_active ? $t('open.webhooks.disable') : $t('open.webhooks.enable') }}
              </button>
              <button class="btn btn-ghost btn-sm" @click="openEditModal(cfg)">{{ $t('open.apps.edit') }}</button>
              <button class="btn btn-ghost btn-sm text-red-600 hover:text-red-700" @click="handleDelete(cfg.id)">{{ $t('open.apps.delete') }}</button>
            </div>
          </div>
        </div>
      </div>

      <!-- Empty -->
      <div v-if="!loading && configs.length === 0" class="empty-state">
        <div class="empty-state-icon">
          <Icon name="link" size="xl" />
        </div>
        <h3 class="empty-state-title">{{ $t('open.webhooks.emptyTitle') }}</h3>
        <p class="empty-state-description">{{ $t('open.webhooks.emptyDesc') }}</p>
      </div>
    </div>

    <!-- Payload Format Guide -->
    <div class="card mt-6">
      <div class="card-body">
        <div class="flex items-center justify-between cursor-pointer select-none" @click="showPayloadGuide = !showPayloadGuide">
          <div>
            <h3 class="text-lg font-semibold text-ink">{{ $t('open.webhooks.guideTitle') }}</h3>
            <p class="text-sm text-ink-3 mt-0.5">{{ $t('open.webhooks.guideSubtitle') }}</p>
          </div>
          <Icon :name="showPayloadGuide ? 'chevronDown' : 'chevronRight'" size="md" class="text-ink-3 transition-transform duration-200" />
        </div>

        <div v-if="showPayloadGuide" class="mt-5 space-y-5 animate-fade-in">
          <!-- HTTP Request -->
          <div>
            <h4 class="text-sm font-semibold text-ink mb-2">{{ $t('open.webhooks.httpRequest') }}</h4>
            <div class="code-block text-xs leading-relaxed">
              <span class="text-emerald-400">POST</span> <span class="text-amber-300">{your_webhook_url}</span>
            </div>
          </div>

          <!-- Headers -->
          <div>
            <h4 class="text-sm font-semibold text-ink mb-2">{{ $t('open.webhooks.requestHeaders') }}</h4>
            <div class="code-block text-xs leading-relaxed">
<pre class="whitespace-pre-wrap"><span class="text-ink-3">Content-Type:</span> <span class="text-amber-300">application/json</span>
<span class="text-ink-3">X-Webhook-ID:</span>      <span class="text-amber-300">evt_1a2b3c4d5e6f...</span>        <span class="text-ink-2">  // {{ $t('open.webhooks.cmtEventId') }}</span>
<span class="text-ink-3">X-Webhook-Event:</span>   <span class="text-amber-300">wallet.low_balance</span>          <span class="text-ink-2">  // {{ $t('open.webhooks.cmtEventType') }}</span>
<span class="text-ink-3">X-Webhook-Timestamp:</span> <span class="text-amber-300">1717740600</span>                 <span class="text-ink-2">  // {{ $t('open.webhooks.cmtTimestamp') }}</span>
<span class="text-ink-3">X-Webhook-Signature:</span> <span class="text-amber-300">a3f8b2c1d4e5...</span>            <span class="text-ink-2">  // {{ $t('open.webhooks.cmtSignature') }}</span></pre>
            </div>
          </div>

          <!-- Signature Verification -->
          <div>
            <h4 class="text-sm font-semibold text-ink mb-2">{{ $t('open.webhooks.signatureTitle') }}</h4>
            <p class="text-xs text-ink-2 mb-2">{{ $t('open.webhooks.signatureDesc') }}</p>
            <div class="code-block text-xs leading-relaxed">
<pre class="whitespace-pre-wrap"><span class="text-ink-3">// {{ $t('open.webhooks.cmtSignAlgorithm') }}</span>
<span class="text-sky-400">signature</span> = <span class="text-emerald-400">HMAC-SHA256</span>(<span class="text-sky-400">secret_key</span>, <span class="text-sky-400">timestamp</span> + <span class="text-amber-300">"."</span> + <span class="text-sky-400">request_body</span>)

<span class="text-ink-3">// {{ $t('open.webhooks.cmtVerify') }}</span>
<span class="text-violet-400">if</span> (<span class="text-sky-400">your_signature</span> === <span class="text-sky-400">header['X-Webhook-Signature']</span>) → <span class="text-emerald-400">✓ {{ $t('open.webhooks.signatureValid') }}</span></pre>
            </div>
          </div>

          <!-- Response Handling -->
          <div>
            <h4 class="text-sm font-semibold text-ink mb-2">{{ $t('open.webhooks.responseTitle') }}</h4>
            <div class="text-xs text-ink-2 space-y-1">
              <p>{{ $t('open.webhooks.respOkPrefix') }} <span class="font-mono text-emerald-600 bg-emerald-50 px-1.5 py-0.5 rounded">2xx</span> {{ $t('open.webhooks.respOkSuffix') }}</p>
              <p>{{ $t('open.webhooks.retryRule') }}</p>
              <p>{{ $t('open.webhooks.autoDisableRule') }}</p>
            </div>
          </div>

          <!-- Event Payloads -->
          <div>
            <h4 class="text-sm font-semibold text-ink mb-3">{{ $t('open.webhooks.payloadTitle') }}</h4>

            <div class="space-y-4">
              <!-- wallet.low_balance -->
              <div>
                <div class="flex items-center gap-2 mb-2">
                  <span class="badge badge-primary text-xs">wallet.low_balance</span>
                  <span class="text-xs text-ink-3">{{ $t('open.webhooks.lowBalanceDesc') }}</span>
                </div>
                <div class="code-block text-xs leading-relaxed">
<pre class="whitespace-pre-wrap">{
  <span class="text-ink-3">"event_id"</span>:   <span class="text-amber-300">"evt_1a2b3c4d5e6f..."</span>,
  <span class="text-ink-3">"event_type"</span>: <span class="text-amber-300">"wallet.low_balance"</span>,
  <span class="text-ink-3">"tenant_id"</span>:  <span class="text-violet-400">213</span>,
  <span class="text-ink-3">"timestamp"</span>:  <span class="text-amber-300">"2025-01-15T10:30:00Z"</span>,
  <span class="text-ink-3">"data"</span>: {
    <span class="text-ink-3">"tenant_code"</span>:       <span class="text-amber-300">"acme"</span>,
    <span class="text-ink-3">"tenant_name"</span>:      <span class="text-amber-300">"ACME Corp"</span>,
    <span class="text-ink-3">"available_balance"</span>: <span class="text-violet-400">87.116193</span>,
    <span class="text-ink-3">"warning_threshold"</span>: <span class="text-violet-400">87.180000</span>,
    <span class="text-ink-3">"wallet_id"</span>:         <span class="text-violet-400">456</span>
  }
}</pre>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Create/Edit Modal -->
    <n-modal
      v-model:show="showModal"
      preset="card"
      :title="modalMode === 'create' ? $t('open.webhooks.createTitle') : $t('open.webhooks.editTitle')"
      :style="{ width: '600px' }"
      :bordered="false"
    >
      <div class="space-y-4">
        <div>
          <label class="input-label">{{ $t('open.webhooks.nameLabel') }}</label>
          <n-input v-model:value="form.name" type="text" :placeholder="$t('open.webhooks.namePlaceholder')" />
        </div>
        <div>
          <label class="input-label">{{ $t('open.webhooks.urlLabel') }}</label>
          <n-input v-model:value="form.url" type="url" placeholder="https://example.com/webhook" />
        </div>
        <div>
          <label class="input-label">{{ $t('open.webhooks.eventsLabel') }}</label>
          <div class="flex items-center gap-2 mt-1">
            <span class="badge badge-primary">wallet.low_balance</span>
            <span class="text-xs text-ink-3">{{ $t('open.webhooks.lowBalanceDesc') }}</span>
          </div>
        </div>
        <div>
          <label class="input-label">{{ $t('open.webhooks.maxFailuresLabel') }}</label>
          <n-input
            :value="String(form.max_consecutive_failures)"
            type="number"
            min="1"
            max="100"
            @update:value="(v: string | null) => { form.max_consecutive_failures = Number(v) }"
          />
          <p class="input-hint">{{ $t('open.webhooks.maxFailuresHint') }}</p>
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

    <!-- Secret Key Modal -->
    <n-modal
      v-model:show="showSecretModal"
      preset="card"
      :title="$t('open.webhooks.secretTitle')"
      :style="{ width: '600px' }"
      :bordered="false"
    >
      <div class="rounded-xl bg-amber-50 border border-amber-200 p-4 mb-4">
        <p class="text-sm text-amber-800 font-medium">{{ $t('open.webhooks.secretWarning') }}</p>
      </div>
      <div>
        <label class="input-label">{{ $t('open.webhooks.secretKeyLabel') }}</label>
        <div class="flex items-center gap-2">
          <code class="code-block flex-1 text-sm break-all">{{ newSecretKey }}</code>
          <button class="btn btn-ghost btn-sm" :aria-label="$t('open.webhooks.copySecretAria')" @click="copyToClipboard(newSecretKey)">
            <Icon name="copy" size="sm" />
          </button>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button class="btn btn-primary" @click="showSecretModal = false">{{ $t('open.webhooks.savedClose') }}</button>
        </div>
      </template>
    </n-modal>

    <!-- Delivery Logs Modal -->
    <n-modal
      v-model:show="showLogsModal"
      preset="card"
      :title="$t('open.webhooks.deliveryLogs')"
      :style="{ width: '800px' }"
      :bordered="false"
    >
      <!-- Filter tabs -->
      <div class="mb-4">
        <div class="tabs">
          <button
            class="tab"
            :class="{ 'tab-active': logsStatusFilter === '' }"
            @click="setLogsFilter('')"
          >{{ $t('open.webhooks.filterAll') }}</button>
          <button
            class="tab"
            :class="{ 'tab-active': logsStatusFilter === 'delivered' }"
            @click="setLogsFilter('delivered')"
          >{{ $t('open.webhooks.filterDelivered') }}</button>
          <button
            class="tab"
            :class="{ 'tab-active': logsStatusFilter === 'failed' }"
            @click="setLogsFilter('failed')"
          >{{ $t('open.webhooks.filterFailed') }}</button>
        </div>
      </div>

      <div class="max-h-[60vh] overflow-y-auto">
        <!-- Loading -->
        <div v-if="logsLoading" class="text-center py-12">
          <div class="spinner h-6 w-6 mx-auto"></div>
        </div>

        <!-- Empty -->
        <div v-else-if="logs.length === 0" class="text-center py-12 text-ink-3">
          <p>{{ $t('open.webhooks.logsEmpty') }}</p>
          <p class="text-xs mt-1 text-ink-3">{{ $t('open.webhooks.logsEmptyHint') }}</p>
        </div>

        <!-- Log list -->
        <div v-else class="space-y-2">
          <div
            v-for="log in logs"
            :key="log.id"
            class="rounded-xl border p-3 transition-colors"
            :class="isLogSuccess(log) ? 'border-line hover:bg-surface-2' : 'border-red-200 bg-red-50/30 hover:bg-red-50/50'"
          >
            <!-- Row 1: event type + status badge + time -->
            <div class="flex items-center justify-between mb-2">
              <div class="flex items-center gap-2">
                <span class="badge text-xs" :class="isLogSuccess(log) ? 'badge-success' : 'badge-danger'">
                  {{ isLogSuccess(log) ? $t('open.webhooks.logSuccess') : $t('open.webhooks.logFail') }}
                </span>
                <span class="badge badge-primary text-xs">{{ log.event_type || $t('open.webhooks.unknownEvent') }}</span>
              </div>
              <span class="text-xs text-ink-3">{{ log.created_at }}</span>
            </div>

            <!-- Row 2: details -->
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-4 text-xs text-ink-3">
                <span>
                  HTTP
                  <span class="font-mono font-medium" :class="isLogSuccess(log) ? 'text-emerald-600' : 'text-red-600'">
                    {{ formatStatus(log.response_status) }}
                  </span>
                </span>
                <span>{{ $t('open.webhooks.attemptN', { n: log.attempt }) }}</span>
                <span v-if="log.response_time_ms">
                  <span :class="log.response_time_ms > 3000 ? 'text-amber-600 font-medium' : ''">{{ log.response_time_ms }}ms</span>
                </span>
              </div>
              <div class="flex items-center gap-1">
                <button
                  v-if="!isLogSuccess(log)"
                  class="btn btn-ghost btn-sm text-xs"
                  @click="handleRetry(log.event_id)"
                >{{ $t('open.webhooks.retry') }}</button>
              </div>
            </div>

            <!-- Row 3: error message -->
            <p v-if="log.error_message" class="mt-2 text-xs text-red-600 bg-red-100/60 rounded-lg px-2 py-1 break-all">
              {{ log.error_message }}
            </p>
          </div>
        </div>
      </div>

      <!-- Pagination -->
      <template #footer v-if="logsTotal > logsPageSize">
        <div class="flex items-center justify-between">
          <span class="text-xs text-ink-3">
            {{ $t('open.webhooks.logsSummary', { total: logsTotal, page: logsPage, pages: logsTotalPages }) }}
          </span>
          <div class="flex items-center gap-2">
            <button
              class="btn btn-ghost btn-sm"
              :disabled="logsPage <= 1"
              @click="goToLogsPage(logsPage - 1)"
            >{{ $t('open.webhooks.prevPage') }}</button>
            <button
              class="btn btn-ghost btn-sm"
              :disabled="logsPage >= logsTotalPages"
              @click="goToLogsPage(logsPage + 1)"
            >{{ $t('open.webhooks.nextPage') }}</button>
          </div>
        </div>
      </template>
    </n-modal>
  </div>
</template>
