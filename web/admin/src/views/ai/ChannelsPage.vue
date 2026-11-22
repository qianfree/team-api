<script setup lang="ts">
import { ref, reactive, onMounted, h, computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Tag, Button, Space, Switch, Dropdown, Doption, Modal, Message, Radio, InputNumber, Select, Tooltip } from '@arco-design/web-vue'
import { IconInfoCircle, IconRefresh, IconDelete } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import type { FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ChannelModelTestModal from '@/components/ChannelModelTestModal.vue'
import ChannelWizard from '@/components/channel/ChannelWizard.vue'
import { useExport } from '@/composables/useExport'
import { usePluginOptions } from '@/composables/usePluginOptions'
import { hasPermission } from '@/utils/permission'
import { providerTypeOptions, providerTypeName, filterProviderOption, providerCategoryMap, filterTypeOptionsByCategory, baseURLTypeOptions, providerDefaultURLs } from '@/constants/channel'

const router = useRouter()
const message = Message

const providerTagColor: Record<number, string> = {
  1: 'green', 2: 'arcoblue', 3: 'orangered', 8: 'green', 15: 'arcoblue',
}

// === Channel List ===
const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })
const filterType = ref<number | undefined>(undefined)
const filterStatus = ref<string | undefined>(undefined)
const filterSearch = ref('')
const filterID = ref<number | undefined>(undefined)
const filterModel = ref('')
const filterBaseURL = ref('')

const statusOptions = [
  { label: '全部状态', value: '' },
  { label: '启用', value: 'active' }, { label: '禁用', value: 'disabled' }, { label: '测试中', value: 'testing' },
]
const breakerTagColor: Record<number, string> = { 0: 'green', 1: 'red', 2: 'orange' }
const breakerLabel: Record<number, string> = { 0: '正常', 1: '熔断', 2: '半开' }

// 调度状态悬浮说明：渠道级熔断 / 半开探活 / 模型级熔断的语义区分。
function breakerTooltip(state: number, models: number): string {
  if (state === 1) return '渠道级熔断中：该渠道已被调度器硬排除，请求会路由到其他渠道。上游修复后可点击「重置健康度」立即复位熔断。'
  if (state === 2) return '渠道半开探活中：冷却期已过，调度器按窗口放行少量真实请求验证上游恢复，探测成功即自动闭合。'
  if (models > 0) return `渠道本体正常，但 ${models} 个模型处于熔断/半开：这些模型的请求会被排除或进入探测限流。`
  return '调度运行正常，无熔断。'
}

const tierLabel: Record<string, string> = { primary: '首选', secondary: '备用', reserve: '保底' }
const tierTagColor: Record<string, string> = { primary: 'arcoblue', secondary: 'orange', reserve: 'gray' }
const tierOptions = [
  { label: '首选（承接主要流量）', value: 'primary' },
  { label: '备用（零星保温流量，主力饱和时溢出承接）', value: 'secondary' },
  { label: '保底（仅前两层不可用时使用）', value: 'reserve' },
]

function healthColor(score: number | null | undefined) {
  if (score === null || score === undefined) return '#94a3b8'
  if (score >= 80) return '#10b981'
  if (score >= 50) return '#f59e0b'
  return '#ef4444'
}

function openDetail(row: any) {
  router.push({ name: 'AdminChannelDetail', params: { id: row.id } })
}

// === 渠道模型快捷检测（不进详情页，弹窗内逐模型发起测试） ===
const showChannelTest = ref(false)
const testTarget = ref<any>(null)

function openChannelTest(row: any) {
  testTarget.value = row
  showChannelTest.value = true
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: '名称', dataIndex: 'name', width: 140 },
  {
    title: '类型', dataIndex: 'type', width: 140,
    render({ record }) {
      const label = providerTypeName[record.type] || `Unknown(${record.type})`
      // JS 任务插件渠道：类型下方标注绑定的插件 key（分发器按 plugin_key 绑定调度）
      if (record.type === 43) {
        const nodes = [h(Tag, { color: providerTagColor[record.type], size: 'small' }, () => label)]
        if (record.plugin_key) {
          nodes.push(h('span', {
            style: 'font-size:12px;color:var(--color-text-3);overflow:hidden;text-overflow:ellipsis;white-space:nowrap',
            title: record.plugin_key,
          }, record.plugin_key))
        } else {
          nodes.push(h('span', { style: 'font-size:12px;color:#e6532e' }, '未绑定插件'))
        }
        return h('div', { style: 'display:flex;flex-direction:column;gap:2px;line-height:1.3' }, nodes)
      }
      return h(Tag, { color: providerTagColor[record.type], size: 'small' }, () => label)
    },
  },
  { title: 'Base URL', dataIndex: 'base_url', width: 250, ellipsis: true },
  {
    title: 'Key 数', dataIndex: 'key_count', width: 80,
    render({ record }) {
      const n = record.key_count ?? 0
      return h(Tag, { size: 'small', color: n > 1 ? 'arcoblue' : 'gray' }, () => String(n))
    },
  },
  {
    title: '层级', dataIndex: 'tier', width: 120,
    render({ record }) {
      // 无编辑权限时只读展示
      if (!hasPermission('channel:edit')) {
        return h(Tag, { color: tierTagColor[record.tier] || 'gray', size: 'small' }, () => tierLabel[record.tier] || record.tier || '-')
      }
      return h(Select, {
        modelValue: record.tier,
        size: 'small',
        style: 'width: 108px',
        options: [
          { label: '首选', value: 'primary' },
          { label: '备用', value: 'secondary' },
          { label: '保底', value: 'reserve' },
        ],
        'onUpdate:modelValue': (val: any) => { record.tier = val },
        onChange: (val: any) => saveTier(record, val),
      })
    },
  },
  {
    title: '权重', dataIndex: 'weight', width: 100,
    render({ record }) {
      // 无编辑权限时只读展示
      if (!hasPermission('channel:edit')) return h('span', {}, record.weight)
      return h(InputNumber, {
        modelValue: record.weight,
        min: 0,
        max: 100,
        size: 'small',
        disabled: record._saving,
        style: 'width: 84px',
        'onUpdate:modelValue': (val: number | undefined) => { record.weight = val ?? 0 },
        onChange: (val: number | undefined) => onWeightChange(record, val),
      })
    },
  },
  {
    title: '健康度', dataIndex: 'health_score', width: 80,
    render({ record }) {
      if (record.health_score === null || record.health_score === undefined) return h('span', { style: 'color:#94a3b8' }, 'N/A')
      const score = h('span', { style: { color: healthColor(record.health_score), fontWeight: 600 } }, record.health_score.toFixed(0))
      // 渠道分是各模型均值，单个模型全挂会被其余健康模型摊薄（10 健康 + 1 全挂 ≈ 90 分绿灯）。
      // 最差模型低于健康档时补一行提示，让"是哪个模型拖后腿"在列表页直接可见。
      // disabled / testing 渠道不在目录快照，无最差项数据。
      const worst = record.worst_model_score
      if (record.status !== 'active' || !record.worst_model || worst === null || worst === undefined || worst >= 80) {
        return score
      }
      return h('div', { style: 'display:flex; flex-direction:column; gap:2px; line-height:1.3' }, [
        score,
        h('span', {
          style: `color:${healthColor(worst)}; font-size:12px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap`,
          title: `最差模型 ${record.worst_model}：${worst.toFixed(0)} 分`,
        }, `⚠ ${record.worst_model} ${worst.toFixed(0)}`),
      ])
    },
  },
  {
    title: '调度状态', dataIndex: 'breaker_state', width: 110,
    render({ record }) {
      // disabled / testing 渠道不在目录快照中，熔断状态无意义，置灰展示
      if (record.status !== 'active') {
        return h('span', { style: 'color:#94a3b8' }, '—')
      }
      const state = record.breaker_state ?? 0
      const models = record.breaker_models ?? 0
      const tag = h(Tag, { color: breakerTagColor[state], size: 'small' }, () => breakerLabel[state])
      const badge = models > 0
        ? h('span', { style: 'font-size:12px;color:#f59e0b;margin-left:4px;font-weight:600' }, `${models}`)
        : null
      const trigger = h('span', { style: 'display:inline-flex;gap:4px;align-items:center;cursor:help' }, [tag, badge])
      const content = () => h('div', { style: 'line-height:1.8' }, [
        h('div', null, breakerTooltip(state, models)),
        (state === 1 || state === 2 || models > 0) && hasPermission('channel:edit')
          ? h('a', { style: 'color:#165dff;cursor:pointer', onClick: () => resetHealth(record) }, '重置健康度')
          : null,
      ])
      return h(Tooltip, null, { default: () => trigger, content })
    },
  },
  {
    // 启停独立成列：开关状态即渠道状态（active=开）。开关受控（modelValue 绑 record.status），
    // 点击只弹确认框，确认后由 toggleStatus 乐观更新驱动开关联动；取消则开关不动。
    title: '状态', dataIndex: 'status', width: 110,
    render({ record }) {
      const nodes = [
        h(Switch, {
          modelValue: record.status === 'active',
          size: 'small',
          loading: !!record._toggling,
          disabled: !hasPermission('channel:edit'),
          onChange: () => confirmAction(
            `确定${record.status === 'active' ? '禁用' : '启用'}该渠道？`,
            () => toggleStatus(record)),
        }),
      ]
      // testing 渠道开关为关，但语义是「测试中」而非「禁用」，补标签区分
      if (record.status === 'testing') {
        nodes.push(h(Tag, { color: 'orange', size: 'small' }, () => '测试中'))
      }
      return h('span', { style: 'display:inline-flex;align-items:center;gap:6px' }, nodes)
    },
  },
  {
    // 日常动作（检测/详情）常驻；低频/危险动作（重置健康度/删除）收进「更多」下拉，避免操作列撑爆换行
    title: '操作', dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      // 破坏性写操作按权限点渲染（super_admin 在 hasPermission 内直接放行）。
      const moreItems = []
      if (hasPermission('channel:edit')) {
        moreItems.push(h(Doption, {
          onClick: () => confirmAction('确定重置该渠道健康度？', () => resetHealth(record)),
        }, { icon: () => h(IconRefresh), default: () => '重置健康度' }))
      }
      if (hasPermission('channel:delete')) {
        // 删除不可逆，在下拉里标红，避免顺手点到
        moreItems.push(h(Doption, {
          class: 'doption-danger',
          onClick: () => confirmAction('确定删除该渠道？', () => deleteChannel(record), true),
        }, { icon: () => h(IconDelete), default: () => '删除' }))
      }
      const nodes = [
        h(Button, {
          size: 'small',
          onClick: () => openChannelTest(record),
        }, () => '检测'),
        h(Button, {
          size: 'small',
          type: 'primary',
          onClick: () => openDetail(record),
        }, () => '详情'),
      ]
      if (moreItems.length) {
        // 文字按钮 + 悬停展开：日常视线焦点留在检测/详情，更多低频动作悬停即现
        nodes.push(h(Dropdown, { trigger: 'hover' }, {
          default: () => h(Button, { size: 'small', type: 'text' }, () => '更多'),
          content: () => moreItems,
        }))
      }
      return h(Space, { size: 4 }, () => nodes)
    },
  },
]

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = { page: pagination.current, page_size: pagination.pageSize }
    if (filterType.value) params.type = filterType.value
    if (filterStatus.value) params.status = filterStatus.value
    if (filterSearch.value) params.search = filterSearch.value
    if (filterID.value) params.id = filterID.value
    if (filterModel.value) params.model = filterModel.value
    if (filterBaseURL.value) params.base_url = filterBaseURL.value
    const res: any = await request.get('/admin/channels', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    // 记录本次加载时已持久化的权重/层级，供行内编辑失败回滚
    data.value.forEach((r: any) => { r._savedWeight = r.weight; r._tierSaved = r.tier })
    pagination.total = res.data?.data?.total || res.data?.total || 0
  } catch {
    data.value = []; pagination.total = 0
  } finally { loading.value = false }
}

function handleFilter() { pagination.current = 1; fetchData() }

// === 创建表单（已停用：创建改由 ChannelWizard 三步向导承担） ===
// 下面的 form / formRules / handleSubmit 已不再被模板引用（列表页不渲染旧 Modal，
// openCreate 只负责打开展示向导）。保留是为了：字段默认值与校验口径仍有一处可查，
// 且详情页的编辑弹窗沿用同一套字段命名。新增字段请改 ChannelWizard，不要在这里加。
const showModal = ref(false)
const formLoading = ref(false)
const formRef = ref<FormInstance>()

const formRules = computed(() => ({
  name: [{ required: true, message: '请输入渠道名称' }],
  type: [{ required: true, message: '请选择供应商类型' }],
  // Key 不在表单规则里校验：多行 Key 的「至少一行」「名称不重复」都在提交时判断，
  // 否则 AForm 只会盯着绑定了 field 的那一个控件。
  // JS 任务插件渠道必须绑定具体插件（type=43），其余类型无此项
  ...(form.type === 43 ? { plugin_key: [{ required: true, message: '请选择绑定的插件' }] } : {}),
}))


// 多 Key 创建：一个上游站点的多个分组（官方 / 逆向 / 稳定F5）应该一次建完，
// 而不是建完渠道再回详情页一个个补。空行在提交时过滤掉。
type KeyDraft = { name: string; api_key: string; priority: number; source_kind: string }

function emptyKeyDraft(priority = 100): KeyDraft {
  return { name: '', api_key: '', priority, source_kind: 'unknown' }
}

// 来源标记仅展示与筛选，不参与调度；但多分组渠道排障时它能一眼区分官方与逆向
const sourceKindOptions = [
  { label: '未标注', value: 'unknown' },
  { label: '官方直连', value: 'official' },
  { label: '逆向/聚合', value: 'reverse' },
]

const form = reactive({
  name: '', type: 1, base_url: '', base_url_type: '',
  keys: [emptyKeyDraft()] as KeyDraft[],
  priority: 0, weight: 100, max_concurrency: 100, tier: 'primary',
  strict_capacity: false, test_model: '', remark: '', status: 'active',
  use_proxy: false, plugin_key: '',
})

// 创建渠道改由三步向导承担（ChannelWizard）：基础信息 → 凭证 → 模型预览。
// 向导内部自带表单与校验，这里的 form 只服务于上面已停用的旧 Modal。
const showWizard = ref(false)

function openCreate() {
  showWizard.value = true
}

/** 向导创建成功：刷新列表并直接进入详情页（减少一次「回列表再找」） */
function onWizardCreated(id: number | string) {
  fetchData()
  if (id) {
    router.push({ name: 'AdminChannelDetail', params: { id } })
  }
}

function addKeyDraft() {
  // 优先级递减：默认第一个为主 Key，后续为备 Key（调度按 priority DESC, id ASC 选取）
  const prev = form.keys[form.keys.length - 1]
  const next = (prev?.priority ?? 100) - 10
  form.keys.push(emptyKeyDraft(next > 0 ? next : 0))
}

function removeKeyDraft(index: number) {
  form.keys.splice(index, 1)
}

// === 供应商分类胶囊（分类过滤 + 联动类型下拉） ===
const providerCategory = ref('basic')
const typeOptions = computed(() => filterTypeOptionsByCategory(providerCategory.value))
// 切换分类：当前类型不在分类内时回落到首个选项（单选项分类即自动选中）；
// form.type 变化会触发上面的 watch，插件加载/清理由它接管
watch(providerCategory, () => {
  if (!typeOptions.value.some(o => o.value === form.type)) {
    form.type = typeOptions.value[0].value
  }
})

// JS 插件下拉选项：类型切到 43 时懒加载；切走时清掉残留绑定
// （须在 form 声明之后注册：watch 注册即求值 getter，放前面会触发 TDZ）
const { pluginOptions, loadPluginOptions } = usePluginOptions()
watch(() => form.type, (t) => {
  if (t !== 43) form.plugin_key = ''
  else loadPluginOptions()
})

async function handleSubmit(done: () => void) {
  const errors = await formRef.value?.validate()
  if (errors) { return false }

  // 多 Key 提交：过滤空白行（只填了名称没填密钥的行视为未填），名称重复直接拦下，
  // 名称留空交给后端自动编号（官方/官方-2 这类）。
  const filled = form.keys.filter(k => k.api_key.trim())
  if (filled.length === 0) {
    message.warning('请至少填写一个 API Key')
    return false
  }
  const seen = new Set<string>()
  for (const k of filled) {
    const name = k.name.trim()
    if (!name) continue
    if (seen.has(name)) {
      message.warning(`Key 名称重复：${name}`)
      return false
    }
    seen.add(name)
  }

  formLoading.value = true
  try {
    const { keys: _keys, ...rest } = form
    await request.post('/admin/channels', {
      ...rest,
      keys: filled.map(k => ({
        name: k.name.trim(),
        api_key: k.api_key.trim(),
        priority: k.priority ?? 0,
        source_kind: k.source_kind || 'unknown',
      })),
    })
    message.success(filled.length > 1 ? `创建成功（${filled.length} 个 Key）` : '创建成功')
    done(); fetchData()
  } catch { return false } finally { formLoading.value = false }
}

async function deleteChannel(row: any) {
  try { await request.delete(`/admin/channels/${row.id}`); message.success('删除成功'); fetchData() }
  catch { /* interceptor handles error toast */ }
}

// 重置渠道健康度：熔断复位 + 成功率恢复，渠道立即恢复被调度选择的能力。
async function resetHealth(row: any) {
  try {
    await request.post(`/admin/channels/${row.id}/reset-health`)
    message.success('已重置健康度')
    fetchData()
  } catch { /* interceptor handles error toast */ }
}

/**
 * 下拉菜单 / 状态开关里的二次确认。
 *
 * 这些动作原先用 Popconfirm 包按钮，但 Popconfirm 依附于触发元素，放进下拉里会随菜单
 * 收起一起消失；开关自带状态也不适合包 Popconfirm。统一改用 Modal.confirm，与其他页面一致。
 */
function confirmAction(content: string, onOk: () => void, danger = false) {
  Modal.confirm({
    title: '确认操作',
    content,
    okText: '确定',
    cancelText: '取消',
    okButtonProps: danger ? { status: 'danger' } : undefined,
    onOk,
  })
}

// 快捷启用/禁用渠道：复用 PUT /admin/channels/{id}。
// status 为 active → 禁用；其它（disabled/testing）→ 启用为 active。
async function toggleStatus(record: any) {
  if (record._toggling) return
  const isActive = record.status === 'active'
  const nextStatus = isActive ? 'disabled' : 'active'
  const prevStatus = record.status
  record._toggling = true
  record.status = nextStatus // 乐观更新，状态 Tag 即刻变化
  try {
    await request.put(`/admin/channels/${record.id}`, {
      status: nextStatus,
    })
    message.success(nextStatus === 'active' ? '已启用' : '已禁用')
  } catch {
    record.status = prevStatus // 失败回滚，错误提示由 request 拦截器统一处理
  } finally {
    record._toggling = false
  }
}

// === 行内编辑（权重 / 层级） ===
// 行内编辑复用 PUT /admin/channels/{id}，仅提交变更字段（其余字段留空不更新）。
const weightTimers = new Map<number, any>()

function onWeightChange(record: any, val: number | undefined) {
  if (val === undefined || val === null) {
    // 清空字段时取消待提交的防抖任务，避免误提交旧值
    const timer = weightTimers.get(record.id)
    if (timer) { clearTimeout(timer); weightTimers.delete(record.id) }
    return
  }
  const timer = weightTimers.get(record.id)
  if (timer) clearTimeout(timer)
  // 防抖：连续点击步进按钮或连续输入时，只提交最后一次值
  weightTimers.set(record.id, setTimeout(() => saveWeight(record, val), 350))
}

async function saveWeight(record: any, val: number) {
  if (record._saving || val === record._savedWeight) return
  const prev = record._savedWeight
  record._saving = true
  try {
    await request.put(`/admin/channels/${record.id}`, {
      weight: val,
    })
    record._savedWeight = val
    message.success('权重已更新')
  } catch {
    record.weight = prev // 失败回滚显示值
  } finally {
    record._saving = false
  }
}

async function saveTier(record: any, val: string) {
  if (!val || record._saving || val === record._tierSaved) return
  const prev = record._tierSaved
  record._saving = true
  try {
    await request.put(`/admin/channels/${record.id}`, {
      tier: val,
    })
    record._tierSaved = val
    message.success('层级已更新')
  } catch {
    record.tier = prev // 失败回滚
  } finally {
    record._saving = false
  }
}

onMounted(fetchData)

// === OAuth ===
const showOAuthDialog = ref(false)
const oauthStep2 = ref(false)
const oauthLoading = ref(false)
const oauthForm = reactive({
  platform: 'claude' as string,
  auth_mode: 'browser' as string,
  scope: 'full' as string,
  oauth_type: 'code_assist' as string,
  session_key: '',
  code: '',
  state: '',
  session_id: '',
})

async function handleOAuthStart() {
  oauthLoading.value = true
  try {
    const res: any = await request.post('/admin/channels/oauth/auth-url', {
      platform: oauthForm.platform,
      auth_mode: oauthForm.auth_mode,
      scope: oauthForm.scope,
      oauth_type: oauthForm.oauth_type,
      session_key: oauthForm.session_key || undefined,
    })
    const data = res.data?.data || res.data
    if (data?.auth_url) {
      // 浏览器模式：打开授权链接，进入第二步
      oauthForm.session_id = data.session_id
      window.open(data.auth_url, '_blank')
      oauthForm.code = ''
      oauthForm.state = ''
      oauthStep2.value = true
    } else if (data?.key_id) {
      // Cookie 模式：已完成
      message.success('Cookie 授权成功，渠道已创建')
      showOAuthDialog.value = false
      fetchData()
    }
  } catch { /* interceptor handles error */ }
  finally { oauthLoading.value = false }
}

async function handleOAuthExchange() {
  if (!oauthForm.code) { message.warning('请输入授权码'); return }
  oauthLoading.value = true
  try {
    await request.post('/admin/channels/oauth/exchange', {
      session_id: oauthForm.session_id,
      code: oauthForm.code,
      state: oauthForm.state || undefined,
    })
    message.success('OAuth 授权成功，渠道已创建')
    showOAuthDialog.value = false
    oauthStep2.value = false
    fetchData()
  } catch { /* interceptor handles error */ }
  finally { oauthLoading.value = false }
}

const showSchedulingGuide = ref(false)

const { exporting, exportFile } = useExport({
  url: '/admin/channels/export',
  getFilters: () => ({
    type: filterType.value,
    status: filterStatus.value,
    search: filterSearch.value,
    id: filterID.value,
    model: filterModel.value,
    base_url: filterBaseURL.value,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader title="渠道管理" description="管理 AI 模型供应商渠道（每渠道一个 Key）">
      <template #actions>
        <AButton type="primary" @click="openCreate">创建渠道</AButton>
        <AButton type="outline" status="success" @click="showOAuthDialog = true">官方渠道授权</AButton>
        <ADropdown trigger="hover">
          <AButton :loading="exporting">导出</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">导出 CSV</ADoption>
            <ADoption @click="exportFile('xlsx')">导出 Excel</ADoption>
          </template>
        </ADropdown>
      </template>
    </PageHeader>

    <!-- 渠道调度说明（点击弹窗） -->
    <div class="scheduling-hint" @click="showSchedulingGuide = true">
      <IconInfoCircle /> 了解优先级、权重、亲和与容量如何共同调度 →
    </div>

    <!-- 调度说明弹窗 -->
    <AModal v-model:visible="showSchedulingGuide" title="新版渠道调度说明" :width="680" :footer="false">
      <div class="scheduling-guide">
        <p class="guide-intro">新版渠道调度开启时，请求按以下规则选择渠道：</p>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">1</span>候选渠道</div>
          <p>先筛选已启用、支持当前模型、符合租户范围且存在可用 Key 的渠道。健康度低于 20 的渠道通常会被排除；如果全部低于 20，则保留作为降级候选。</p>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">2</span>优先级与权重</div>
          <p>数字越大优先级越高，仅最高可用优先级组参与分配。同组通过加权稳定选路建立新亲和，<code>权重=0</code> 的渠道不参与调度；健康度 50-79 时有效权重减半，20-49 时降至 1/4。</p>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">3</span>渠道亲和</div>
          <p>首次请求或亲和失效后，调度器按权重稳定选择渠道。请求成功后，同一租户、用户、API Key 和模型会尽量复用该渠道，默认有效期为 30 分钟，后续成功会刷新有效期，以提高上游缓存命中率。</p>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">4</span>故障与容量</div>
          <p>亲和渠道发生硬失败时会清除绑定并重新选择。渠道达到并发上限时，仅当前请求临时溢出到其他可用渠道，不覆盖原亲和；后续请求仍会优先尝试原渠道。</p>
        </section>

        <div class="guide-example">
          <div class="guide-example-title">配置示例</div>
          <p><code>优先级=100</code> 的主力渠道可用时，不会选择 <code>优先级=50</code> 的备用渠道；主力组不可用后才会降级。</p>
          <p>同一优先级内设置 <code>权重=70</code> 和 <code>权重=30</code>，表示大量新亲和主体约按 7:3 建立绑定。由于后续请求保持亲和，用户请求量不同会使总请求比例偏离 7:3。</p>
        </div>
      </div>
    </AModal>

    <!-- Filters -->
    <ACard :bordered="false" class="mb-4">
      <ASpace wrap>
        <AInputNumber v-model="filterID" placeholder="渠道 ID" :min="1" allow-clear style="width: 120px" @change="handleFilter" @clear="handleFilter" />
        <ASelect v-model="filterType" :options="[{ label: '全部类型', value: '' }, ...providerTypeOptions]" placeholder="供应商类型" allow-clear allow-search style="width: 180px" @change="handleFilter" />
        <AInput v-model="filterModel" placeholder="搜索模型名..." allow-clear style="width: 160px" @keydown.enter="handleFilter" @clear="handleFilter" />
        <ASelect v-model="filterStatus" :options="statusOptions" placeholder="状态" allow-clear style="width: 120px" @change="handleFilter" />
        <AInput v-model="filterBaseURL" placeholder="搜索地址..." allow-clear style="width: 220px" @keydown.enter="handleFilter" @clear="handleFilter" />
        <AInput v-model="filterSearch" placeholder="搜索渠道名..." allow-clear style="width: 200px" @keydown.enter="handleFilter" @clear="handleFilter" />
        <AButton @click="handleFilter">搜索</AButton>
      </ASpace>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: 1310 }"
        :stripe="true"
        row-key="id"
        :row-click="openDetail"
        card-title-key="name"
        card-subtitle-key="base_url"
        card-badge-key="tier"
        :card-fields="['type', 'status', 'health_score', 'breaker_state', 'weight']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchData" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }" />
      </div>
    </ACard>

    <!-- 创建渠道向导：基础信息 → 凭证 → 模型预览（预览结果在创建后按 Key 名称回填导入） -->
    <ChannelWizard v-model:visible="showWizard" @created="onWizardCreated" />

    <!-- 渠道模型检测弹窗（行「检测」按钮入口） -->
    <ChannelModelTestModal
      v-model:visible="showChannelTest"
      :channel-id="testTarget?.id ?? null"
      :channel-name="testTarget?.name"
    />

    <!-- OAuth Dialog -->
    <AModal v-model:visible="showOAuthDialog" title="官方渠道 OAuth 授权" :width="560" :footer="false" :mask-closable="false">
      <!-- Step 1: Choose platform & mode -->
      <div v-if="!oauthStep2">
        <AForm :model="oauthForm" layout="vertical">
          <AFormItem label="选择平台" required>
            <ARadioGroup v-model="oauthForm.platform">
              <Radio value="claude">Claude</Radio>
              <Radio value="openai">OpenAI</Radio>
              <Radio value="codex">Codex</Radio>
              <Radio value="gemini">Gemini</Radio>
            </ARadioGroup>
          </AFormItem>
          <AFormItem v-if="oauthForm.platform === 'claude'" label="授权模式">
            <ARadioGroup v-model="oauthForm.auth_mode">
              <Radio value="browser">浏览器授权</Radio>
              <Radio value="cookie">Cookie 授权 (sessionKey)</Radio>
            </ARadioGroup>
          </AFormItem>
          <AFormItem v-if="oauthForm.auth_mode === 'cookie'" label="Session Key">
            <AInput v-model="oauthForm.session_key" type="textarea" :auto-size="{ minRows: 2 }" placeholder="粘贴 claude.ai 的 sessionKey cookie 值" />
          </AFormItem>
          <AFormItem v-if="oauthForm.platform === 'claude'" label="授权范围">
            <ARadioGroup v-model="oauthForm.scope">
              <Radio value="full">完整权限</Radio>
              <Radio value="inference">仅推理</Radio>
            </ARadioGroup>
          </AFormItem>
          <AButton type="primary" :loading="oauthLoading" long @click="handleOAuthStart">
            {{ oauthForm.auth_mode === 'cookie' ? '执行 Cookie 授权' : '生成授权链接' }}
          </AButton>
        </AForm>
      </div>
      <!-- Step 2: Enter code -->
      <div v-else>
        <AAlert type="info" class="mb-4">请在弹出窗口中完成授权，将回调 URL 中的 code 参数粘贴到下方。</AAlert>
        <AForm :model="oauthForm" layout="vertical">
          <AFormItem label="Authorization Code" required>
            <AInput v-model="oauthForm.code" placeholder="粘贴 code 参数值" />
          </AFormItem>
          <AFormItem label="State（可选）">
            <AInput v-model="oauthForm.state" placeholder="粘贴 state 参数值（如有）" />
          </AFormItem>
          <ASpace direction="vertical" fill class="w-full">
            <AButton type="primary" :loading="oauthLoading" long @click="handleOAuthExchange">换取令牌</AButton>
            <AButton long @click="oauthStep2 = false">返回上一步</AButton>
          </ASpace>
        </AForm>
      </div>
    </AModal>
  </div>
</template>

<style scoped>
/* 多 Key 草稿行：固定 + 弹性列。刻意不用视口媒体查询——
   弹窗宽度是 min(920px, 100vw-32px)，与断点依据的视口宽度不同步，
   窄窗口下改列数只会让密钥输入框被挤出行外。minmax(0,1fr) 保证可收缩。 */
.key-draft-row {
  display: grid;
  grid-template-columns: 10rem minmax(0, 1fr) 5.5rem 6.5rem auto;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.key-draft-priority,
.key-draft-source {
  width: 100%;
}
.table-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 16px;
}
/* 统计栏移入底部后，去掉全局样式的下边距，与分页栏垂直居中 */
.table-footer :deep(.table-stats) {
  margin-bottom: 0;
}
.scheduling-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 16px;
  font-size: 13px;
  color: var(--color-text-3);
  cursor: pointer;
  transition: color 0.2s;
  user-select: none;
}
.scheduling-hint:hover {
  color: rgb(var(--arcoblue-6));
}
.scheduling-guide {
  color: var(--color-text-1);
  font-size: 14px;
  line-height: 1.7;
}
.guide-intro {
  margin: 0 0 14px;
  color: var(--color-text-2);
}
.guide-section {
  margin-bottom: 14px;
}
.guide-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  font-weight: 600;
}
.guide-index {
  display: inline-flex;
  width: 22px;
  height: 22px;
  align-items: center;
  justify-content: center;
  flex: 0 0 22px;
  border-radius: 50%;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
  font-size: 12px;
}
.guide-section p,
.guide-example p {
  margin: 0;
}
.guide-example {
  padding: 14px 16px;
  border-radius: 6px;
  background: var(--color-fill-2);
}
.guide-example-title {
  margin-bottom: 6px;
  font-weight: 600;
}
.guide-example p + p {
  margin-top: 8px;
}
.scheduling-guide code {
  padding: 1px 4px;
  border-radius: 3px;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
}
.field-help {
  color: var(--color-text-3);
  font-size: 12px;
}
.form-group-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-2);
  margin: 12px 0 12px;
  padding-left: 8px;
  border-left: 3px solid #165dff;
  line-height: 1.2;
}
/* Base URL 输入框 + 地址形态选择并排 */
.base-url-row {
  display: flex;
  gap: 8px;
  width: 100%;
}
/* 供应商分类胶囊条：置于表单顶部，视觉上与表单分组标题对齐 */
.provider-capsules {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 4px;
  border-radius: var(--ta-radius, 6px);
  background: var(--color-fill-1);
}
.provider-capsules__label {
  font-size: 12px;
  color: var(--color-text-3);
}
</style>

<style>
/* 下拉里的危险动作：颜色是唯一的视觉区分，必须标出来。
   弹层由 Trigger teleport 到 body 下，页面 scoped 样式够不到，只能全局定义；
   hover 覆盖 Arco 自带的 .arco-dropdown-option:not(…disabled):hover 颜色回置。 */
.arco-dropdown-option.doption-danger,
.arco-dropdown-option.doption-danger:not(.arco-dropdown-option-disabled):hover {
  color: rgb(var(--red-6));
}
</style>
