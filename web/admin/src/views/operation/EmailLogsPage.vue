<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, watch, h } from 'vue'
import { Tag, Button } from '@arco-design/web-vue'
import { IconSearch, IconRefresh } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

const activeTab = ref<'send-logs' | 'verify-codes'>('send-logs')

// ====== Tab 1: 邮件发送记录（ntf_send_log）======
const sendLoading = ref(false)
const sendData = ref<any[]>([])
const sendPagination = reactive({
	current: 1, pageSize: 20, total: 0,
	showPageSize: true, pageSizeOptions: [10, 20, 50],
})
const sendFilter = reactive({
	status: '',
	recipient: '',
	date_range: [] as string[],
})

const statusColor: Record<string, string> = { sent: 'green', failed: 'red', pending: 'orange' }
const statusLabel: Record<string, string> = { sent: tr('operation.emailLogs.status.sent'), failed: tr('operation.emailLogs.status.failed'), pending: tr('operation.emailLogs.status.pending') }

const sendColumns: TableColumnData[] = [
	{ title: 'ID', dataIndex: 'id', width: 80 },
	{ title: tr('operation.emailLogs.colRecipient'), dataIndex: 'recipient', width: 200, ellipsis: true },
	{ title: tr('operation.common.colSubject'), dataIndex: 'subject', width: 200, ellipsis: true },
	{ title: tr('operation.emailLogs.colTemplate'), dataIndex: 'template_code', width: 120, ellipsis: true, render({ record }) { return record.template_code || '-' } },
	{
		title: tr('monitor.col.status'), dataIndex: 'status', width: 90,
		render({ record }) {
			return h(Tag, { color: statusColor[record.status] || 'gray', size: 'small' }, () => statusLabel[record.status] || record.status)
		},
	},
	{ title: tr('operation.emailLogs.colRetry'), dataIndex: 'retry_count', width: 60 },
	{
		title: tr('operation.emailLogs.colError'), dataIndex: 'error_message', width: 220, ellipsis: true,
		render({ record }) {
			return record.error_message ? h('span', { style: 'color:#f53f3f' }, record.error_message) : '-'
		},
	},
	{ title: tr('operation.emailLogs.colSentAt'), dataIndex: 'sent_at', width: 170, render({ record }) { return record.sent_at || record.created_at } },
	{
		title: tr('monitor.col.actions'), dataIndex: 'actions', width: 70, fixed: 'right',
		render({ record }) {
			return h(Button, { size: 'mini', type: 'text', onClick: () => fetchSendDetail(record.id) }, () => tr('operation.common.detail'))
		},
	},
]

async function fetchSendData() {
	sendLoading.value = true
	try {
		const params: Record<string, any> = { page: sendPagination.current, page_size: sendPagination.pageSize }
		if (sendFilter.status) params.status = sendFilter.status
		if (sendFilter.recipient) params.recipient = sendFilter.recipient
		if (sendFilter.date_range.length === 2) {
			params.start_date = sendFilter.date_range[0]
			params.end_date = sendFilter.date_range[1]
		}
		const res: any = await request.get('/admin/email/send-logs', { params })
		const raw = res.data?.data
		sendData.value = (Array.isArray(raw?.list) ? raw.list : []).filter(Boolean)
		sendPagination.total = Number(raw?.total) || 0
	} catch {
		sendData.value = []
		sendPagination.total = 0
	} finally {
		sendLoading.value = false
	}
}

function handleSendFilter() { sendPagination.current = 1; fetchSendData() }
function handleSendReset() {
	sendFilter.status = ''
	sendFilter.recipient = ''
	sendFilter.date_range = []
	sendPagination.current = 1
	fetchSendData()
}

// 详情抽屉
const detailLoading = ref(false)
const showDetail = ref(false)
const detailRecord = ref<any>(null)
async function fetchSendDetail(id: number) {
	detailLoading.value = true
	showDetail.value = true
	try {
		const res: any = await request.get(`/admin/email/send-logs/${id}`)
		detailRecord.value = res.data?.data || null
	} catch {
		detailRecord.value = null
	} finally {
		detailLoading.value = false
	}
}

// ====== Tab 2: 验证码记录（sys_email_verify_codes）======
const codeLoading = ref(false)
const codeData = ref<any[]>([])
const codePagination = reactive({
	current: 1, pageSize: 20, total: 0,
	showPageSize: true, pageSizeOptions: [10, 20, 50],
})
const codeFilter = reactive({ email: '', purpose: '', used: '' })

const purposeColor: Record<string, string> = { register: 'arcoblue', reset_password: 'orange', change_email: 'cyan' }
const purposeLabel: Record<string, string> = { register: tr('operation.emailLogs.purpose.register'), reset_password: tr('operation.emailLogs.purpose.reset_password'), change_email: tr('operation.emailLogs.purpose.change_email') }

const codeColumns: TableColumnData[] = [
	{ title: 'ID', dataIndex: 'id', width: 80 },
	{ title: tr('operation.emailLogs.colEmail'), dataIndex: 'email', width: 220, ellipsis: true },
	{
		title: tr('operation.emailLogs.colCode'), dataIndex: 'code', width: 110,
		render({ record }) {
			return h('span', { style: 'font-family:monospace;letter-spacing:2px;font-weight:600;color:#165dff' }, record.code)
		},
	},
	{
		title: tr('operation.emailLogs.colPurpose'), dataIndex: 'purpose', width: 100,
		render({ record }) {
			return h(Tag, { color: purposeColor[record.purpose] || 'gray', size: 'small' }, () => purposeLabel[record.purpose] || record.purpose)
		},
	},
	{ title: tr('operation.emailLogs.colValidUntil'), dataIndex: 'expires_at', width: 170 },
	{
		title: tr('operation.emailLogs.colUsed'), dataIndex: 'used_at', width: 100,
		render({ record }) {
			return h(Tag, { color: record.used_at ? 'green' : 'gray', size: 'small' }, () => record.used_at ? tr('operation.emailLogs.usedYes') : tr('operation.emailLogs.usedNo'))
		},
	},
	{ title: tr('operation.emailLogs.colRequestedAt'), dataIndex: 'created_at', width: 170 },
]

async function fetchCodeData() {
	codeLoading.value = true
	try {
		const params: Record<string, any> = { page: codePagination.current, page_size: codePagination.pageSize }
		if (codeFilter.email) params.email = codeFilter.email
		if (codeFilter.purpose) params.purpose = codeFilter.purpose
		if (codeFilter.used) params.used = codeFilter.used
		const res: any = await request.get('/admin/email/verify-codes', { params })
		const raw = res.data?.data
		codeData.value = (Array.isArray(raw?.list) ? raw.list : []).filter(Boolean)
		codePagination.total = Number(raw?.total) || 0
	} catch {
		codeData.value = []
		codePagination.total = 0
	} finally {
		codeLoading.value = false
	}
}

function handleCodeFilter() { codePagination.current = 1; fetchCodeData() }
function handleCodeReset() {
	codeFilter.email = ''
	codeFilter.purpose = ''
	codeFilter.used = ''
	codePagination.current = 1
	fetchCodeData()
}

// 切 Tab 懒加载
const loaded = reactive({ 'send-logs': false, 'verify-codes': false })
watch(activeTab, (v) => {
	if (v === 'verify-codes' && !loaded['verify-codes']) {
		loaded['verify-codes'] = true
		fetchCodeData()
	}
})

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminEmailLogs' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
	if (skipFirstActivate) {
		skipFirstActivate = false
		return
	}
	activeTab.value === 'verify-codes' ? fetchCodeData() : fetchSendData()
})

onMounted(() => {
	loaded['send-logs'] = true
	fetchSendData()
})
</script>

<template>
	<div class="page-table">
		<PageHeader :title="$t('route.emailLogs')" :description="$t('operation.emailLogs.desc')" />

		<a-tabs v-model:active-key="activeTab">
			<!-- 邮件发送记录 -->
			<a-tab-pane key="send-logs" :title="$t('route.emailLogs')">
				<a-card :bordered="false" class="mb-4">
					<div class="filter-bar">
						<a-select v-model="sendFilter.status" :placeholder="$t('monitor.col.status')" allow-clear style="width: 140px" @change="handleSendFilter">
							<a-option value="sent">{{ $t('operation.emailLogs.status.sent') }}</a-option>
							<a-option value="failed">{{ $t('operation.emailLogs.status.failed') }}</a-option>
						</a-select>
						<a-input v-model="sendFilter.recipient" :placeholder="$t('operation.emailLogs.colRecipient')" allow-clear style="width: 220px" @keydown.enter="handleSendFilter" />
						<ResponsiveRangePicker v-model="sendFilter.date_range" style="width: 260px" format="YYYY-MM-DD" />
						<div class="filter-actions">
							<a-button type="primary" @click="handleSendFilter"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</a-button>
							<a-button @click="handleSendReset"><template #icon><IconRefresh /></template>{{ $t('monitor.action.reset') }}</a-button>
						</div>
					</div>
				</a-card>

				<a-card :bordered="false">
					<ResponsiveTable
						:columns="sendColumns"
						:data="sendData"
						:loading="sendLoading"
						:scroll="{ x: 1300 }"
						:bordered="false"
						:stripe="true"
						size="small"
						row-key="id"
						card-title-key="recipient"
						card-subtitle-key="subject"
						card-badge-key="status"
						:card-fields="['template_code', 'retry_count', 'sent_at', { key: 'error_message', full: true }]"
					/>
					<div class="table-footer">
						<TableStats :total="sendPagination.total" />
						<a-pagination
							v-model:current="sendPagination.current"
							v-model:page-size="sendPagination.pageSize"
							:total="sendPagination.total"
							:page-size-options="sendPagination.pageSizeOptions"
							show-page-size
							@change="fetchSendData"
							@page-size-change="(s: number) => { sendPagination.pageSize = s; sendPagination.current = 1; fetchSendData() }"
						/>
					</div>
				</a-card>
			</a-tab-pane>

			<!-- 验证码记录 -->
				<a-tab-pane key="verify-codes" :title="$t('operation.emailLogs.tabCodes')">
					<a-card :bordered="false" class="mb-4">
						<div class="filter-bar">
							<a-input v-model="codeFilter.email" :placeholder="$t('operation.emailLogs.colEmail')" allow-clear style="width: 220px" @keydown.enter="handleCodeFilter" />
							<a-select v-model="codeFilter.purpose" :placeholder="$t('operation.emailLogs.colPurpose')" allow-clear style="width: 140px" @change="handleCodeFilter">
								<a-option value="register">{{ $t('operation.emailLogs.purpose.register') }}</a-option>
								<a-option value="reset_password">{{ $t('operation.emailLogs.purpose.reset_password') }}</a-option>
								<a-option value="change_email">{{ $t('operation.emailLogs.purpose.change_email') }}</a-option>
							</a-select>
							<a-select v-model="codeFilter.used" :placeholder="$t('operation.emailLogs.colUsed')" allow-clear style="width: 140px" @change="handleCodeFilter">
								<a-option value="true">{{ $t('operation.emailLogs.usedYes') }}</a-option>
								<a-option value="false">{{ $t('operation.emailLogs.usedNo') }}</a-option>
							</a-select>
							<div class="filter-actions">
								<a-button type="primary" @click="handleCodeFilter"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</a-button>
								<a-button @click="handleCodeReset"><template #icon><IconRefresh /></template>{{ $t('monitor.action.reset') }}</a-button>
							</div>
						</div>
					</a-card>

				<a-card :bordered="false">
					<ResponsiveTable
						:columns="codeColumns"
						:data="codeData"
						:loading="codeLoading"
						:scroll="{ x: 1000 }"
						:bordered="false"
						:stripe="true"
						size="small"
						row-key="id"
						card-title-key="email"
						card-subtitle-key="code"
						card-badge-key="purpose"
						:card-fields="['expires_at', 'used_at', 'created_at']"
					/>
					<div class="table-footer">
						<TableStats :total="codePagination.total" />
						<a-pagination
							v-model:current="codePagination.current"
							v-model:page-size="codePagination.pageSize"
							:total="codePagination.total"
							:page-size-options="codePagination.pageSizeOptions"
							show-page-size
							@change="fetchCodeData"
							@page-size-change="(s: number) => { codePagination.pageSize = s; codePagination.current = 1; fetchCodeData() }"
						/>
					</div>
				</a-card>
			</a-tab-pane>
		</a-tabs>

		<!-- 详情抽屉 -->
		<a-drawer v-model:visible="showDetail" :width="560" :title="$t('operation.emailLogs.detailTitle')">
			<a-spin :loading="detailLoading" class="w-full">
				<template v-if="detailRecord">
					<a-descriptions :column="1" bordered size="medium">
						<a-descriptions-item :label="$t('operation.emailLogs.colRecipient')">{{ detailRecord.recipient }}</a-descriptions-item>
						<a-descriptions-item :label="$t('operation.common.colSubject')">{{ detailRecord.subject }}</a-descriptions-item>
						<a-descriptions-item :label="$t('operation.emailLogs.colTemplate')">{{ detailRecord.template_code || '-' }}</a-descriptions-item>
						<a-descriptions-item :label="$t('monitor.col.status')">
							<Tag :color="statusColor[detailRecord.status] || 'gray'" size="small">{{ statusLabel[detailRecord.status] || detailRecord.status }}</Tag>
						</a-descriptions-item>
						<a-descriptions-item :label="$t('operation.emailLogs.labelRetryCount')">{{ detailRecord.retry_count }}</a-descriptions-item>
						<a-descriptions-item :label="$t('operation.emailLogs.colSentAt')">{{ detailRecord.sent_at || '-' }}</a-descriptions-item>
						<a-descriptions-item :label="$t('operation.emailLogs.labelTenantUser')">{{ detailRecord.tenant_id || '-' }} / {{ detailRecord.user_id || '-' }}</a-descriptions-item>
						<a-descriptions-item v-if="detailRecord.error_message" :label="$t('operation.emailLogs.colError')">
							<span style="color: #f53f3f">{{ detailRecord.error_message }}</span>
						</a-descriptions-item>
					</a-descriptions>
					<div v-if="detailRecord.body" class="mt-4">
						<h4 style="margin-bottom: 8px; color: var(--ta-text-primary)">{{ $t('operation.emailLogs.bodyTitle') }}</h4>
						<pre class="email-body">{{ detailRecord.body }}</pre>
					</div>
				</template>
			</a-spin>
		</a-drawer>
	</div>
</template>

<style scoped>
.table-footer {
	display: flex;
	justify-content: flex-end;
	padding-top: 16px;
}
.email-body {
	background: var(--color-fill-2, var(--color-fill-2));
	padding: 12px;
	border-radius: 6px;
	font-size: 12px;
	max-height: 400px;
	overflow: auto;
	white-space: pre-wrap;
	word-break: break-all;
}
</style>
