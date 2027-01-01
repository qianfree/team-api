<script setup lang="ts">
import { ref, reactive, computed, onMounted, h, nextTick, onBeforeUnmount, watch } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave } from 'vue-router'
import { Tag, Button, Popconfirm, Message, RadioGroup, Radio, InputNumber, Input, Switch } from '@arco-design/web-vue'
import { IconSearch, IconDown } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { capabilitySummary, refRoleLabels } from '@/utils/capability'
import ChannelModelTestModal from '@/components/ChannelModelTestModal.vue'
import CapabilityCell from '@/components/CapabilityCell.vue'
import { providerTypeOptions, providerCategoryMap, filterTypeOptionsByCategory, categoryOfType, filterProviderOption, baseURLTypeOptions, upstreamProtocolOptions, upstreamProtocolHelp, protocolConfigurableTypes, defaultUpstreamProtocol, endpointOverrideTypes, endpointOverrideFields, endpointOverrideHelp } from '@/constants/channel'
import { usePluginOptions } from '@/composables/usePluginOptions'
import { I18nT } from 'vue-i18n'
import { tr } from '@/i18n'
import * as echarts from 'echarts'
import { useChartTheme } from '@/utils/chartTheme'
import { useThemeStore } from '@/stores/theme'

const route = useRoute()
const router = useRouter()
const themeStore = useThemeStore()
// ECharts 主题名（ta-light / ta-dark），明暗切换时需销毁实例按新主题重建
const chartTheme = useChartTheme()

// 明暗主题切换：ECharts 实例的主题只能在 init 时指定，销毁后按新主题重建再重绘
watch(() => themeStore.isDark, () => {
  if (trendChart) {
    trendChart.dispose()
    trendChart = null
    nextTick(renderTrendChart)
  }
})

const channelId = route.params.id as string

const loading = ref(false)
const detail = ref<any>(null)
const activeTab = ref('info')

const statusTagColor: Record<string, string> = { active: 'green', disabled: 'orangered', testing: 'arcoblue' }
const statusLabel: Record<string, string> = { active: tr('monitor.state.enabled'), disabled: tr('monitor.state.disabled'), testing: tr('channel.status.testing') }
const breakerTagColor: Record<number, string> = { 0: 'green', 1: 'red', 2: 'orange' }
const breakerLabel: Record<number, string> = { 0: tr('channel.list.breakerNormal'), 1: tr('channel.list.breakerOpen'), 2: tr('channel.list.breakerHalfOpen') }
const tierLabel: Record<string, string> = { primary: tr('channel.tier.primary'), secondary: tr('channel.tier.secondary'), reserve: tr('channel.tier.reserve') }
const tierTagColor: Record<string, string> = { primary: 'arcoblue', secondary: 'orange', reserve: 'gray' }

// 凭证冷却剩余秒数 → 人类可读（后端返回 Redis TTL，最长为策略里的 credCooldownSeconds）
function formatCooldown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds || 0))
  if (s < 60) return tr('channel.detail.cooldownSec', { n: String(s) })
  return tr('channel.detail.cooldownMinSec', { min: String(Math.floor(s / 60)), sec: String(s % 60).padStart(2, '0') })
}
const tierOptions = [
  { label: tr('channel.create.tierPrimary'), value: 'primary' },
  { label: tr('channel.create.tierSecondary'), value: 'secondary' },
  { label: tr('channel.create.tierReserve'), value: 'reserve' },
]
const healthColor = (score: number | null | undefined) => {
  if (score === null || score === undefined) return '#94a3b8'
  if (score >= 80) return '#10b981'
  if (score >= 50) return '#f59e0b'
  return '#ef4444'
}

async function fetchDetail() {
  loading.value = true
  try {
    const res: any = await request.get(`/admin/channels/${channelId}`)
    detail.value = res.data?.data || res.data
  } catch {
    // error handled by interceptor
  } finally {
    loading.value = false
  }
}

// === JS 插件渠道（type=43）：插件有效模型清单 ===
// 用于能力配置提示：启用能力行的上游模型必须 ∈ 绑定插件支持清单，否则调度能选中
// 渠道但提交链会 400（用户侧表现为「配了渠道却无可用渠道/调用失败」）。判定与后端
// SetChannelAbilities 校验、运行期 jsbridge 校验同口径：trim(upstream_model) 为空
// 回落平台模型名，大小写不敏感。清单经 upstream_models 端点获取——type=43 时后端
// 直接返回插件 manifest 清单（含 modelsFromConfig 扩展，不触上游），按 owned_by
// 前缀 js: 识别；清单拉不到时不判（提示缺位，后端保存校验兜底）。
const isJSPluginChannel = computed(() => detail.value?.type === 43)
const pluginSupportedModels = ref<string[]>([])
const pluginModelsLoaded = ref(false)

async function loadPluginSupportedModels() {
  if (!isJSPluginChannel.value || !detail.value?.plugin_key) {
    pluginSupportedModels.value = []
    pluginModelsLoaded.value = false
    return
  }
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/upstream_models`, { _suppressErrorMsg: true } as any)
    const data = res.data?.data || res.data
    const prefix = `js:${detail.value.plugin_key}`
    pluginSupportedModels.value = (data?.list || [])
      .filter((m: any) => m.owned_by === prefix)
      .map((m: any) => String(m.id))
    pluginModelsLoaded.value = true
  } catch {
    pluginSupportedModels.value = []
    pluginModelsLoaded.value = false
  }
}

// 类型/绑定变化时重拉清单（编辑抽屉换绑插件保存后 fetchDetail 会触发本 watch）
watch(() => [detail.value?.type, detail.value?.plugin_key], () => { loadPluginSupportedModels() })

const pluginSupportedSet = computed(() =>
  new Set(pluginSupportedModels.value.map(m => m.trim().toLowerCase())))

// pluginSupportedSummary 清单摘要文案（前 8 个，超出折叠）
const pluginSupportedSummary = computed(() => {
  const list = pluginSupportedModels.value
  if (!list.length) return tr('channel.ability.emptyList')
  return list.length <= 8 ? list.join('、') : tr('channel.ability.listMore', { list: list.slice(0, 8).join('、'), count: String(list.length) })
})

// pluginRejectsModel 上游模型是否不在插件支持清单内（清单未就绪时不判）
function pluginRejectsModel(upstream: string, platform: string): boolean {
  if (!pluginModelsLoaded.value) return false
  const name = (upstream || '').trim() || (platform || '').trim()
  if (!name) return false
  return !pluginSupportedSet.value.has(name.toLowerCase())
}

function goBack() {
  router.push({ name: 'AdminChannels' })
}

// === Tab 1: Basic Info ===
const showEditModal = ref(false)
const editLoading = ref(false)
const editForm = reactive({
  type: 0,
  name: '',
  base_url: '',
  base_url_type: '',
  upstream_protocol: '',
  endpoint_overrides: { chat_completions: '', claude_messages: '', responses: '' } as Record<string, string>,
  priority: 0,
  weight: 100,
  max_concurrency: 100,
  tier: 'primary',
  strict_capacity: false,
  test_model: '',
  remark: '',
  status: 'active',
  use_proxy: false,
  web_search_to_google_search: false,
  plugin_key: '',
})

// 端点覆盖：默认折叠为一行摘要（与创建渠道弹窗一致），已有覆盖值时打开弹窗自动展开
const editEndpointExpanded = ref(false)
const editOverriddenEndpointCount = computed(() =>
  endpointOverrideFields.filter(f => (editForm.endpoint_overrides[f.key] || '').trim()).length
)

// JS 任务插件渠道（type=43）绑定插件选项：打开编辑弹窗时懒加载
const { pluginOptions, loadPluginOptions } = usePluginOptions()
const editFormRules = computed(() => ({
  ...(editForm.type === 43 ? { plugin_key: [{ required: true, message: tr('channel.create.pluginRequired') }] } : {}),
}))

// 类型切走 43 时清掉残留的插件绑定，避免提交时带上无效 plugin_key；
// 上游协议随类型联动——Codex 锁定 responses；其它可配置类型仅在当前值为空时落
// 默认（保留详情回填值，避免 openEditModal 赋值 type 触发本 watch 冲掉回填）；
// 切到不可配置类型时清空（后端拒绝非 1/35 类型携带该字段）
watch(() => editForm.type, (t) => {
  if (t !== 43) editForm.plugin_key = ''
  else loadPluginOptions()
  if (t === 35) {
    editForm.upstream_protocol = 'responses'
  } else if (protocolConfigurableTypes.includes(t)) {
    if (!editForm.upstream_protocol) editForm.upstream_protocol = defaultUpstreamProtocol(t)
  } else {
    editForm.upstream_protocol = ''
  }
  // 端点覆盖仅白名单类型可配置，切走时清空残留（后端会拒绝非白名单类型携带该字段）
  if (!endpointOverrideTypes.includes(t)) {
    endpointOverrideFields.forEach(f => { editForm.endpoint_overrides[f.key] = '' })
    editEndpointExpanded.value = false
  }
})

// === 编辑弹窗供应商分类胶囊（与创建渠道表单一致）：按分类过滤类型下拉 ===
const editProviderCategory = ref('basic')
// 当前分类下的类型选项；未知/已下线编号补一个显示项，避免回显成裸数字
const editTypeOptions = computed(() => {
  const opts = filterTypeOptionsByCategory(editProviderCategory.value)
  if (!opts.some(o => o.value === editForm.type)) {
    return [...opts, providerTypeOptions.find(o => o.value === editForm.type) ?? { label: `Unknown (${editForm.type})`, value: editForm.type }]
  }
  return opts
})

// 详情只读区的端点覆盖展示：仅配置了覆盖时渲染（label 与编辑弹窗同源 endpointOverrideFields）
const overriddenEndpoints = computed(() => {
  const eo = detail.value?.endpoint_overrides as Record<string, string> | undefined
  if (!eo) return []
  return endpointOverrideFields
    .filter(f => eo[f.key])
    .map(f => ({ key: f.key, label: f.label, path: eo[f.key] }))
})
const hasEndpointOverrides = computed(() => overriddenEndpoints.value.length > 0)
// 切换分类：已知类型不在分类内时回落到首个选项（插件单选项分类即自动选中）；
// 未知类型保持不动，避免仅切胶囊就被动改写渠道类型
watch(editProviderCategory, () => {
  if (!categoryOfType(editForm.type)) return
  const opts = filterTypeOptionsByCategory(editProviderCategory.value)
  if (!opts.some(o => o.value === editForm.type)) editForm.type = opts[0].value
})

function openEditModal() {
  if (!detail.value) return
  const detailType = detail.value.type ?? 0
  Object.assign(editForm, {
    type: detailType,
    name: detail.value.name || '',
    base_url: detail.value.base_url || '',
    base_url_type: detail.value.base_url_type || '',
    // 数据库迁移时操作不当，这里保存需要手动清除上游协议字段
    upstream_protocol: protocolConfigurableTypes.includes(detailType)
      ? (detail.value.upstream_protocol || defaultUpstreamProtocol(detailType))
      : '',
    endpoint_overrides: {
      chat_completions: detail.value.endpoint_overrides?.chat_completions || '',
      claude_messages: detail.value.endpoint_overrides?.claude_messages || '',
      responses: detail.value.endpoint_overrides?.responses || '',
    },
    priority: detail.value.priority || 0,
    weight: detail.value.weight,
    max_concurrency: detail.value.max_concurrency ?? 100,
    tier: detail.value.tier || 'primary',
    strict_capacity: detail.value.strict_capacity || false,
    test_model: detail.value.test_model || '',
    remark: detail.value.remark || '',
    status: detail.value.status || 'active',
    use_proxy: detail.value.use_proxy || false,
    web_search_to_google_search: detail.value.web_search_to_google_search || false,
    plugin_key: detail.value.plugin_key || '',
  })
  // 已有端点覆盖时直接展开（把已生效的配置亮出来），否则保持折叠
  editEndpointExpanded.value = endpointOverrideFields.some(f => editForm.endpoint_overrides[f.key])
  // 按当前类型定位分类胶囊（未知类型落到「模型厂商」）
  editProviderCategory.value = categoryOfType(editForm.type) ?? 'builtin'
  if (detail.value.type === 43) loadPluginOptions()
  showEditModal.value = true
}

async function handleEditSubmit(done: () => void) {
  editLoading.value = true
  try {
    // 端点覆盖仅白名单类型提交（后端拒绝非白名单类型携带该字段）；
    // 白名单内剥掉空值，全空传 {} 显式清除
    const payload: Record<string, unknown> = { ...editForm }
    if (endpointOverrideTypes.includes(editForm.type)) {
      const cleaned: Record<string, string> = {}
      endpointOverrideFields.forEach(f => {
        const v = (editForm.endpoint_overrides[f.key] || '').trim()
        if (v) cleaned[f.key] = v
      })
      payload.endpoint_overrides = cleaned
    } else {
      delete payload.endpoint_overrides
    }
    await request.put(`/admin/channels/${channelId}`, payload)
    Message.success(tr('channel.detail.updated'))
    done()
    fetchDetail()
  } catch { return false } finally { editLoading.value = false }
}

async function updateStatus(status: string) {
  try {
    await request.put(`/admin/channels/${channelId}`, { status, version: detail.value.version })
    Message.success(tr('channel.detail.statusUpdated'))
    fetchDetail()
  } catch {
    // error handled by interceptor
  }
}

async function deleteChannel() {
  try {
    await request.delete(`/admin/channels/${channelId}`)
    Message.success(tr('channel.detail.deleted'))
    goBack()
  } catch {
    // error handled by interceptor
  }
}

// === Tab 2: Model Abilities ===
const abilitiesLoading = ref(false)
const abilitiesData = ref<any[]>([])
// 记录最近一次与后端同步的能力配置快照，用于判断是否存在尚未落库的内联编辑
const savedAbilitiesSnapshot = ref('')
const abilitySaving = ref(false)
const abilitySavePending = ref(false)
const togglingAbilityKey = ref<string | null>(null)
const openingTestModel = ref<string | null>(null)
const resettingHealthModel = ref<string | null>(null)
const deletingAbilityId = ref<number | null>(null)
const addingAbility = ref(false)

const hasUnsavedAbilities = computed(() => {
  if (!savedAbilitiesSnapshot.value) return false
  return serializeAbilities(abilitiesData.value) !== savedAbilitiesSnapshot.value
})

const abilityColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('channel.ability.colPlatformModel'), dataIndex: 'model_name', width: 160 },

  // 配置操作列
  {
    title: tr('channel.ability.colUpstreamModel'), dataIndex: 'upstream_model', width: 200,
    render({ record }) {
      const upstream = record.upstream_model || record.model_name
      const shared = (upstreamUsage.value.get(upstream) || []).filter((n: string) => n !== record.model_name)
      return h('div', { style: 'display: flex; align-items: center; gap: 6px' }, [
        h(Input, {
          modelValue: record.upstream_model || '',
          size: 'mini',
          placeholder: tr('channel.ability.sameNamePlaceholder'),
          'onUpdate:modelValue': (v: string) => handleUpstreamModelChange(record, v),
          onChange: () => scheduleAbilitySave(tr('channel.ability.upstreamUpdated')),
        }),
        // 上游模型不在绑定插件支持清单内：启用行的能力调度能选中渠道、提交链会 400
        //（后端保存同口径校验会拦截启用行）。禁用行同样标出，提醒重新启用前先修映射。
        isJSPluginChannel.value && pluginRejectsModel(record.upstream_model, record.model_name)
          ? h(Tag, {
            size: 'small',
            color: 'orange',
            title: record.enabled
              ? tr('channel.ability.pluginRejectEnabled', { upstream, plugin: detail.value?.plugin_key })
              : tr('channel.ability.pluginRejectDisabled', { upstream }),
          }, () => tr('channel.ability.pluginUnsupported'))
          : null,
        // 同一上游模型被多个平台模型共用时给出提示：这是合法配置（上游一个聚合名、平台按档位拆名），
        // 标出来是为了让运营一眼认出「这行不是配错了」
        shared.length
          ? h(Tag, {
            size: 'small',
            color: 'arcoblue',
            title: tr('channel.ability.sharedUpstreamTitle', { models: shared.join('、') }),
          }, () => tr('channel.ability.sharedTag', { count: String(shared.length + 1) }))
          : null,
      ])
    },
  },
  {
    title: tr('channel.ability.colCostRatio'), dataIndex: 'cost_ratio', width: 120,
    render({ record }) {
      return h(InputNumber, {
        modelValue: record.cost_ratio ?? 1,
        min: 0.0001,
        max: 100,
        step: 0.05,
        size: 'mini',
        onChange: (v: number) => handleCostRatioChange(record, v),
      })
    },
  },
  // 规格能力声明（迁移 000034）：调度按请求规格（分辨率/时长/宽高比/音频/参考素材）
  // 对候选渠道硬过滤；未声明（不限制）的渠道不受影响。
  // 单元格用 CapabilityCell：分类标签 + 悬停逐维度详情，长声明不再被列宽硬截断；
  // 类别门控：仅 video/image 展示声明，其余显示「—」（与后端 PUT 拦截同口径）
  {
    title: tr('channel.cap.popTitle'), dataIndex: 'capabilities', width: 260,
    render({ record }) {
      return h(CapabilityCell, {
        capabilities: record.capabilities,
        modelName: record.model_name,
        category: modelCategory(record.model_name),
      })
    },
  },
  {
    title: tr('monitor.state.enabled'), dataIndex: 'enabled', width: 80,
    render({ record }) {
      // 用开关而非文字标签：一眼能看出这是可切换项，而不是只读状态
      const key = `${record.id}:enabled`
      return h(Switch, {
        modelValue: !!record.enabled,
        size: 'small',
        loading: togglingAbilityKey.value === key,
        disabled: abilitySaving.value || togglingAbilityKey.value !== null,
        onChange: (v: string | number | boolean) => handleToggleAbility(record, Boolean(v)),
      })
    },
  },

  // 健康监控列（放在右侧，操作按钮前面）
  {
    title: tr('channel.ability.colHealthState'), dataIndex: 'health_score', width: 120,
    render({ record }) {
      return renderHealthBadge(record)
    },
  },
  {
    title: tr('channel.ability.colBreaker'), dataIndex: 'breaker_state', width: 80,
    render({ record }) {
      if (record.breaker_state === null || record.breaker_state === undefined) {
        return h('span', { style: 'color: var(--color-text-4); font-size: 12px' }, '—')
      }
      const color = breakerTagColor[record.breaker_state]
      const label = breakerLabel[record.breaker_state]
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },

  // 操作列（固定在最右侧）
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 260, fixed: 'right',
    render({ record }) {
      const isOpeningTest = openingTestModel.value === record.model_name
      const isResetting = resettingHealthModel.value === record.model_name
      const isDeleting = deletingAbilityId.value === record.id
      return h('div', { style: 'display: flex; align-items: center; gap: 8px' }, [
        // 规格能力声明入口（原在「规格限制」单元格内，统一收进操作列）。
        // 类别门控：仅 video/image 可配置；未收录禁用并提示（后端 PUT 同口径拦截）
        h(Button, {
          size: 'mini',
          type: 'outline',
          disabled: abilitySaving.value || !capabilityConfigurable(record.model_name),
          title: capabilityConfigurable(record.model_name)
            ? ''
            : isUncataloged(record.model_name)
              ? tr('channel.ability.uncatalogedTip')
              : tr('channel.cap.categoryMismatch', { category: modelCategory(record.model_name) }),
          onClick: () => openCapabilityModal(record),
        }, () => tr('channel.ability.capabilityConfig')),
        h(Button, {
          size: 'mini',
          type: 'outline',
          loading: isOpeningTest,
          disabled: openingTestModel.value !== null || isDeleting,
          onClick: () => openModelTest(record.model_name),
        }, () => tr('monitor.action.test')),
        h(Button, {
          size: 'mini',
          loading: isResetting,
          disabled: isResetting || resettingHealthModel.value !== null || isDeleting || (!record.health_score && record.breaker_state === null),
          onClick: () => handleResetModelHealth(record),
        }, () => tr('channel.ability.resetHealthShort')),
        h(Popconfirm, {
          content: tr('channel.ability.confirmRemove'),
          disabled: abilitySaving.value || deletingAbilityId.value !== null,
          onOk: () => handleDeleteAbility(record.id),
        }, () =>
          h(Button, {
            size: 'mini',
            status: 'danger',
            loading: isDeleting,
            disabled: abilitySaving.value || deletingAbilityId.value !== null,
          }, () => tr('channel.ability.remove'))
        ),
      ])
    },
  },
]

// === 模型能力行快捷测试（共用 ChannelModelTestModal，打开即自动测试该模型） ===
const showModelTestModal = ref(false)
const autoTestModel = ref<string | null>(null)

async function openModelTest(modelName: string) {
  if (openingTestModel.value) return
  // 有内联编辑尚未落库（防抖等待中）时先刷写：测试请求按上游模型名路由，
  // 拿旧值测试会误导排查结论
  if (hasUnsavedAbilities.value) {
    openingTestModel.value = modelName
    const ok = await flushAbilitySave()
    openingTestModel.value = null
    if (!ok) return
  }
  autoTestModel.value = modelName
  showModelTestModal.value = true
}

// 关闭弹窗时清除自动测试目标，避免下次打开误触发
watch(showModelTestModal, (v) => {
  if (!v) autoTestModel.value = null
})

async function fetchAbilities() {
  abilitiesLoading.value = true
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/abilities`)
    abilitiesData.value = res.data?.data?.list || res.data?.list || []
    savedAbilitiesSnapshot.value = serializeAbilities(abilitiesData.value)
  } catch { abilitiesData.value = [] } finally { abilitiesLoading.value = false }
}

// serializeAbilities 生成能力表的数据指纹（仅含提交字段），用于脏检查：
// 页面展示字段（健康分/熔断态等）会被后台任务刷新，不能参与比较
function serializeAbilities(list: any[]): string {
  return JSON.stringify(abilityPayload(list).abilities)
}

// submitAbilities 提交能力整表并同步快照（唯一落库入口）
async function submitAbilities(list: any[]): Promise<boolean> {
  try {
    await request.put(`/admin/channels/${channelId}/abilities`, abilityPayload(list))
    savedAbilitiesSnapshot.value = serializeAbilities(list)
    return true
  } catch {
    return false // error handled by interceptor
  }
}

// abilityPayload 组装能力批量提交体（cost_ratio 必须随行提交，否则会被重置为默认值）。
// 协议能力已上收为渠道级 upstream_protocol（编辑弹窗配置），能力项不再携带；
// capabilities（规格能力声明）随行提交，null = 不限制。
function abilityPayload(list: any[]) {
  return {
    channel_id: Number(channelId),
    abilities: list.map(a => ({
      model_name: a.model_name,
      upstream_model: a.upstream_model || '',
      enabled: a.enabled,
      cost_ratio: a.cost_ratio ?? 1,
      capabilities: a.capabilities ?? null,
    })),
  }
}

async function handleToggleAbility(ab: any, value: boolean) {
  if (abilitySaving.value || togglingAbilityKey.value !== null) return
  const key = `${ab.id}:enabled`
  togglingAbilityKey.value = key
  const newList = abilitiesData.value.map(a => a.id === ab.id ? { ...a, enabled: value } : a)
  // 提交失败时不回写 newList，开关按受控 modelValue 保持原状态
  if (await submitAbilities(newList)) {
    abilitiesData.value = newList
    Message.success(value ? tr('channel.ability.modelEnabled') : tr('channel.ability.modelDisabled'))
  }
  togglingAbilityKey.value = null
}

// 能力表内联编辑：成本比例输入过程中 600ms 防抖整表提交；
// 上游模型名仅失焦/回车时提交（避免逐字保存）。提交体 abilityPayload 已包含 upstream_model。
// 防抖等待中的修改在离开页面/切换 Tab/点行内操作时由 flushAbilitySave 强制落库，不会静默丢失。
let abilitySaveTimer: any = null
function scheduleAbilitySave(successMsg: string) {
  abilitySavePending.value = true
  clearTimeout(abilitySaveTimer)
  abilitySaveTimer = setTimeout(async () => {
    abilitySaveTimer = null
    abilitySaving.value = true
    if (await submitAbilities(abilitiesData.value)) Message.success(successMsg)
    abilitySavePending.value = false
    abilitySaving.value = false
  }, 600)
}

// flushAbilitySave 取消防抖立即保存（返回是否成功；无待存修改时直接成功）
async function flushAbilitySave(): Promise<boolean> {
  if (!abilitySaveTimer) return true
  clearTimeout(abilitySaveTimer)
  abilitySaveTimer = null
  abilitySaving.value = true
  const ok = await submitAbilities(abilitiesData.value)
  if (ok) Message.success(tr('channel.ability.saved'))
  abilitySavePending.value = false
  abilitySaving.value = false
  return ok
}

// 工具栏「保存修改」按钮：有未落库的内联修改时出现，点击立即刷写防抖中的修改
async function handleManualSaveAbilities() {
  if (abilitySaving.value) return
  if (abilitySaveTimer) {
    await flushAbilitySave()
    return
  }
  if (hasUnsavedAbilities.value) {
    abilitySaving.value = true
    const ok = await submitAbilities(abilitiesData.value)
    if (ok) Message.success(tr('channel.ability.saved'))
    abilitySaving.value = false
  }
}

function handleCostRatioChange(record: any, value: number) {
  if (!value || value <= 0) return
  record.cost_ratio = value
  scheduleAbilitySave(tr('channel.ability.costRatioUpdated'))
}

function handleUpstreamModelChange(record: any, value: string) {
  record.upstream_model = value
}

// === 规格能力声明（capabilities）配置弹窗 ===
// 交互模型：留空/不勾选 = 该维度不限制；全部留空 = 兼容存量默认放行。
// 调度器按请求规格（分辨率/时长/宽高比/音频/参考素材）对候选渠道做硬过滤，
// 声明写错的直接后果是「请求被错误排除 → 400」，保存前后端都会强校验。
const showCapabilityModal = ref(false)
const capabilityTarget = ref<any>(null)
// 编辑模式：form=常用表单（不编辑 profiles 但保留）；json=高级模式（完整声明含组合约束）
const capabilityMode = ref<'form' | 'json'>('form')
const capabilityJsonText = ref('')
// 图片 / 视频两套完全独立的规格表单（同一弹窗按模型类别二选一渲染与提交）：
// 字段集合、选项词汇、填充与构建互不共享——图片规格不碰时长/音频/参考视频，
// 视频规格不碰输出格式/透明背景/生成张数。blank 工厂供初始定义与整体归零复用。
function blankImageCapForm() {
  return {
    resolutions: [] as string[],
    extraResolutions: '',
    aspectRatios: [] as string[],
    extraAspectRatios: '',
    qualities: [] as string[],
    extraQualities: '',
    formats: [] as string[],
    extraFormats: '',
    transparent: '' as '' | 'true' | 'false',
    maxCount: undefined as number | undefined,
    textOnly: false,
    maxRefImages: undefined as number | undefined,
  }
}
function blankVideoCapForm() {
  return {
    resolutions: [] as string[],
    extraResolutions: '',
    aspectRatios: [] as string[],
    extraAspectRatios: '',
    qualities: [] as string[],
    extraQualities: '',
    minDuration: undefined as number | undefined,
    maxDuration: undefined as number | undefined,
    smartDuration: '' as '' | 'true' | 'false',
    audio: '' as '' | 'true' | 'false',
    textOnly: false,
    refRoles: [] as string[],
    maxRefImages: undefined as number | undefined,
    maxRefVideos: undefined as number | undefined,
    maxRefAudios: undefined as number | undefined,
  }
}
const imageCapForm = reactive(blankImageCapForm())
const videoCapForm = reactive(blankVideoCapForm())

// 三态字段（不限制 / 支持 / 不支持）的分段选项：'' = 不声明该字段
const triOptions: Array<{ label: string; value: '' | 'true' | 'false' }> = [
  { label: tr('channel.cap.unlimited'), value: '' },
  { label: tr('channel.cap.supported'), value: 'true' },
  { label: tr('channel.cap.unsupported'), value: 'false' },
]

// === 图片规格选项（图片模型专属词汇；自定义值仍走输入框追加，后端不限制枚举） ===
// 分辨率：像素级档位
const imageResolutionOptions = ['1K', '2K', '4K', '8K'].map(v => ({ label: v, value: v }))
// 宽高比：图片以方形 / 竖版构图优先排列
const imageRatioOptions = ['1:1', '4:3', '3:4', '16:9', '9:16', '21:9'].map(v => ({ label: v, value: v }))
// 画质（小写归一）
const imageQualityOptions = [
  { label: tr('channel.capCfg.qualityStandard'), value: 'standard' },
  { label: tr('channel.capCfg.qualityHd'), value: 'hd' },
]
// 输出格式（图片专属维度；jpg 统一归一为 jpeg，与后端声明/请求两侧同口径）
const formatOptions = [
  { label: 'PNG', value: 'png' },
  { label: 'JPEG', value: 'jpeg' },
  { label: 'WebP', value: 'webp' },
  { label: 'GIF', value: 'gif' },
  { label: 'SVG', value: 'svg' },
]

// === 视频规格选项（视频模型专属词汇；自定义值仍走输入框追加，后端不限制枚举） ===
// 分辨率：帧级档位
const videoResolutionOptions = ['360P', '480P', '720P', '768P', '1080P', '2K', '4K'].map(v => ({ label: v, value: v }))
// 宽高比：视频以横版 / 竖版画面优先排列
const videoRatioOptions = ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9'].map(v => ({ label: v, value: v }))
// 画质（小写归一；pro 对应 kling 等供应商的 mode=professional 词汇）
const videoQualityOptions = [
  { label: tr('channel.capCfg.qualityStandard'), value: 'standard' },
  { label: tr('channel.capCfg.qualityHd'), value: 'hd' },
  { label: tr('channel.capCfg.qualityPro'), value: 'pro' },
]
// pill 只显示中文短名，原始角色 key 放 title 提示（字段与后端 reference_roles 同源）
const refRoleOptions = Object.entries(refRoleLabels).map(([value, label]) => ({ label, value }))
// profiles（组合约束）表单不可编辑但必须原样透传：独立缓冲，随打开与 JSON↔表单切换同步，
// 避免「JSON 模式改了 profiles 再切回表单保存」时被旧值覆盖丢失
const capabilityProfiles = ref<any[]>([])
// 当前编辑行是否携带组合约束（表单模式只保留不编辑，提示切换 JSON 模式）
const capabilityHasProfiles = computed(() => capabilityProfiles.value.length > 0)
// 当前编辑行的模型类别：表单维度按类别分组（视频专属段对 image 隐藏；
// 入口已按 video|image 门控，此处仅区分 image 与其余）
const capabilityTargetCategory = computed(() => modelCategory(capabilityTarget.value?.model_name || ''))
const capabilityIsImage = computed(() => capabilityTargetCategory.value === 'image')

// fillCapabilityFormFromCaps 能力声明对象 → 表单编辑态（打开弹窗与 JSON→表单切换共用）。
// 严格按类别填充：只填当前类别的表单，另一套整体归零——两套规格互不串场，
// 声明里混入的非本类别字段（如图片模型写了 duration）不进表单、保存时按类别收敛丢弃
function fillCapabilityFormFromCaps(raw: any) {
  const c = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {}
  if (capabilityIsImage.value) {
    Object.assign(imageCapForm, blankImageCapForm())
    imageCapForm.resolutions = [...(c.resolutions || [])]
    imageCapForm.aspectRatios = [...(c.aspect_ratios || [])]
    imageCapForm.qualities = [...(c.qualities || [])]
    imageCapForm.formats = [...(c.formats || [])]
    imageCapForm.transparent = c.support_transparent === undefined || c.support_transparent === null ? '' : String(c.support_transparent) as '' | 'true' | 'false'
    imageCapForm.maxCount = c.max_count > 0 ? c.max_count : undefined
    imageCapForm.textOnly = c.support_references === false
    imageCapForm.maxRefImages = c.max_ref_images > 0 ? c.max_ref_images : undefined
  } else {
    Object.assign(videoCapForm, blankVideoCapForm())
    videoCapForm.resolutions = [...(c.resolutions || [])]
    videoCapForm.aspectRatios = [...(c.aspect_ratios || [])]
    videoCapForm.qualities = [...(c.qualities || [])]
    videoCapForm.minDuration = c.min_duration > 0 ? c.min_duration : undefined
    videoCapForm.maxDuration = c.max_duration > 0 ? c.max_duration : undefined
    videoCapForm.smartDuration = c.smart_duration === undefined || c.smart_duration === null ? '' : String(c.smart_duration) as '' | 'true' | 'false'
    videoCapForm.audio = c.support_audio === undefined || c.support_audio === null ? '' : String(c.support_audio) as '' | 'true' | 'false'
    videoCapForm.textOnly = c.support_references === false
    videoCapForm.refRoles = [...(c.reference_roles || [])]
    videoCapForm.maxRefImages = c.max_ref_images > 0 ? c.max_ref_images : undefined
    videoCapForm.maxRefVideos = c.max_ref_videos > 0 ? c.max_ref_videos : undefined
    videoCapForm.maxRefAudios = c.max_ref_audios > 0 ? c.max_ref_audios : undefined
  }
  capabilityProfiles.value = Array.isArray(c.profiles) ? [...c.profiles] : []
}

// 时长区间校验：下界不得大于上界（即时提示，不等到点确定；时长仅视频表单有）
const capabilityDurationInvalid = computed(() => {
  const { minDuration, maxDuration } = videoCapForm
  return minDuration != null && maxDuration != null && minDuration > maxDuration
})

// JSON 模式实时解析：语法错误与结构错误（非对象）即时反馈，提交与切换共用同一判定
const capabilityJsonState = computed<{ valid: boolean; value?: any; error?: string }>(() => {
  const text = capabilityJsonText.value.trim()
  if (!text) return { valid: true, value: null }
  let parsed: any
  try {
    parsed = JSON.parse(text)
  } catch (e: any) {
    return { valid: false, error: tr('channel.capCfg.syntaxError', { err: e?.message || e }) }
  }
  if (parsed === null || Array.isArray(parsed) || typeof parsed !== 'object') {
    return { valid: false, error: tr('channel.capCfg.mustBeObject') }
  }
  return { valid: true, value: parsed }
})

// JSON 高级模式按类别给字段说明与示例：图片 / 视频规格各自的可编辑字段集不同，
// 提示只列本类别字段，避免「图片模型看到视频示例」的口径混用
const capabilityJsonTip = computed(() => capabilityIsImage.value
  ? tr('channel.capCfg.tipImage')
  : tr('channel.capCfg.tipVideo'))
// JSON 示例为语言无关的字面量，词典只存说明前缀（避免 vue-i18n 把 JSON 花括号当插值解析）
const IMAGE_JSON_EXAMPLE = '{"resolutions":["2K","4K"],"formats":["png","jpeg"],"max_count":4}'
const VIDEO_JSON_EXAMPLE = '{"resolutions":["1080P"],"min_duration":5,"max_duration":15,"aspect_ratios":["16:9"],"profiles":[{"resolutions":["1080P"],"max_duration":15}]}'
const capabilityJsonPlaceholder = computed(() => capabilityIsImage.value
  ? tr('channel.capCfg.placeholderImagePrefix') + IMAGE_JSON_EXAMPLE
  : tr('channel.capCfg.placeholderVideoPrefix') + VIDEO_JSON_EXAMPLE)

// 底部实时摘要：直接复用保存提交体口径（表单模式 = buildCapabilitiesFromForm，JSON 模式 = 已解析对象）
const capabilityLiveSummary = computed(() => {
  if (capabilityMode.value === 'json') return capabilitySummary(capabilityJsonState.value.value)
  return capabilitySummary(buildCapabilitiesFromForm())
})
const capabilityHasInput = computed(() => {
  if (capabilityMode.value === 'json') return capabilityJsonText.value.trim().length > 0
  return !!capabilityLiveSummary.value
})

function toggleCapValue(list: string[], value: string) {
  const idx = list.indexOf(value)
  if (idx >= 0) list.splice(idx, 1)
  else list.push(value)
}

// 清空表单所有维度（含表单不可见的 profiles），回到「不限制」
function resetCapabilityForm() {
  fillCapabilityFormFromCaps({})
  if (capabilityMode.value === 'json') capabilityJsonText.value = ''
}

// 模式切换：切到 JSON 时以当前表单回写文本（避免带出打开弹窗时的旧快照），
// 切回表单时解析 JSON 并回填（JSON 不合法则阻断切换并提示，不丢用户输入）
function switchCapabilityMode(mode: 'form' | 'json') {
  if (mode === capabilityMode.value) return
  if (mode === 'json') {
    if (capabilityDurationInvalid.value) {
      Message.warning(tr('channel.capCfg.durationInvalid'))
      return
    }
    const caps = buildCapabilitiesFromForm()
    capabilityJsonText.value = caps ? JSON.stringify(caps, null, 2) : ''
    capabilityMode.value = 'json'
    return
  }
  const st = capabilityJsonState.value
  if (!st.valid) {
    Message.warning(st.error || tr('channel.capCfg.invalid'))
    return
  }
  fillCapabilityFormFromCaps(st.value || {})
  capabilityMode.value = 'form'
}

// 格式化 JSON：语法不合法时不破坏用户输入，只提示错误
function formatCapabilityJson() {
  const st = capabilityJsonState.value
  if (!st.valid) {
    Message.warning(st.error || tr('channel.capCfg.invalid'))
    return
  }
  capabilityJsonText.value = st.value ? JSON.stringify(st.value, null, 2) : ''
}

async function openCapabilityModal(record: any) {
  // 有内联编辑尚未落库（防抖等待中）时先刷写：整表 PUT 以本地数据为准，不刷写会丢待存修改
  if (abilitySaveTimer && !(await flushAbilitySave())) return
  capabilityTarget.value = record
  capabilityMode.value = 'form'
  capabilityJsonText.value = JSON.stringify(record.capabilities || {}, null, 2)
  fillCapabilityFormFromCaps(record.capabilities || {})
  showCapabilityModal.value = true
}

// mergeCapWhitelist 勾选档位 + 自定义补充输入合并为提交白名单：
// 逗号/空白切分、按 casify 归一（分辨率大写 / 画质格式小写）、去重（后端保存同口径归一）
function mergeCapWhitelist(selected: string[], extra: string, casify: (v: string) => string): string[] {
  const normalize = (v: string) => casify(v.trim())
  const extras = extra.split(/[,，\s]+/).map(normalize).filter(Boolean)
  return [...new Set([...selected.map(normalize), ...extras])]
}

// 输出格式归一：小写 + jpg→jpeg 别名统一（与后端 ValidateCapabilities 同口径）
const normalizeFormat = (v: string) => (v === 'jpg' ? 'jpeg' : v)

// buildCapabilitiesFromForm 表单 → capabilities 提交体；全空返回 null（不限制）。
// 按模型类别走对应表单（公共维度共用归一逻辑）；profiles（组合约束）表单不可编辑：
// 原样透传，防止表单保存整体覆盖丢失。
function buildCapabilitiesFromForm(): any | null {
  const caps: any = {}
  if (capabilityIsImage.value) {
    const resolutions = mergeCapWhitelist(imageCapForm.resolutions, imageCapForm.extraResolutions, v => v.toUpperCase())
    if (resolutions.length) caps.resolutions = resolutions
    const ratios = mergeCapWhitelist(imageCapForm.aspectRatios, imageCapForm.extraAspectRatios, v => v)
    if (ratios.length) caps.aspect_ratios = ratios
    const qualities = mergeCapWhitelist(imageCapForm.qualities, imageCapForm.extraQualities, v => v.toLowerCase())
    if (qualities.length) caps.qualities = qualities
    const formats = mergeCapWhitelist(imageCapForm.formats, imageCapForm.extraFormats, v => normalizeFormat(v.toLowerCase()))
    if (formats.length) caps.formats = formats
    if (imageCapForm.transparent) caps.support_transparent = imageCapForm.transparent === 'true'
    if (imageCapForm.maxCount != null) caps.max_count = imageCapForm.maxCount
    if (imageCapForm.textOnly) {
      // 仅文生图：只声明 support_references=false，不再携带参考数量上限（避免自相矛盾）
      caps.support_references = false
    } else if (imageCapForm.maxRefImages != null) {
      caps.max_ref_images = imageCapForm.maxRefImages
    }
  } else {
    const resolutions = mergeCapWhitelist(videoCapForm.resolutions, videoCapForm.extraResolutions, v => v.toUpperCase())
    if (resolutions.length) caps.resolutions = resolutions
    const ratios = mergeCapWhitelist(videoCapForm.aspectRatios, videoCapForm.extraAspectRatios, v => v)
    if (ratios.length) caps.aspect_ratios = ratios
    const qualities = mergeCapWhitelist(videoCapForm.qualities, videoCapForm.extraQualities, v => v.toLowerCase())
    if (qualities.length) caps.qualities = qualities
    if (videoCapForm.minDuration != null) caps.min_duration = videoCapForm.minDuration
    if (videoCapForm.maxDuration != null) caps.max_duration = videoCapForm.maxDuration
    if (videoCapForm.smartDuration) caps.smart_duration = videoCapForm.smartDuration === 'true'
    if (videoCapForm.audio) caps.support_audio = videoCapForm.audio === 'true'
    if (videoCapForm.textOnly) {
      // 仅文生视频：只声明 support_references=false，不再携带参考角色与数量上限（避免自相矛盾）
      caps.support_references = false
    } else {
      if (videoCapForm.refRoles.length) caps.reference_roles = videoCapForm.refRoles
      if (videoCapForm.maxRefImages != null) caps.max_ref_images = videoCapForm.maxRefImages
      if (videoCapForm.maxRefVideos != null) caps.max_ref_videos = videoCapForm.maxRefVideos
      if (videoCapForm.maxRefAudios != null) caps.max_ref_audios = videoCapForm.maxRefAudios
    }
  }
  // profiles 表单不编辑：取独立缓冲（随打开/JSON 切换同步），防止表单保存整体覆盖丢失
  if (capabilityProfiles.value.length) caps.profiles = capabilityProfiles.value
  return Object.keys(caps).length ? caps : null
}

async function handleCapabilitySubmit(done: (closed: boolean) => void) {
  const target = capabilityTarget.value
  if (!target) return false
  let caps: any | null
  if (capabilityMode.value === 'json') {
    const st = capabilityJsonState.value
    if (!st.valid) {
      Message.warning(st.error || tr('channel.capCfg.invalid'))
      return false // 校验失败保持弹窗打开
    }
    caps = st.value && Object.keys(st.value).length ? st.value : null
  } else {
    if (capabilityDurationInvalid.value) {
      Message.warning(tr('channel.capCfg.durationInvalid'))
      return false
    }
    caps = buildCapabilitiesFromForm()
  }
  const newList = abilitiesData.value.map(a => a.id === target.id ? { ...a, capabilities: caps } : a)
  if (await submitAbilities(newList)) {
    abilitiesData.value = newList
    Message.success(caps ? tr('channel.capCfg.saved') : tr('channel.capCfg.cleared'))
    done(true)
  }
  return false
}

async function handleDeleteAbility(id: number) {
  if (deletingAbilityId.value !== null) return
  // 先落库防抖中的内联修改：整表 PUT 会以本地数据为准，不刷写会把待存修改连同被删行一起提交
  if (abilitySaveTimer && !(await flushAbilitySave())) return
  deletingAbilityId.value = id
  const newList = abilitiesData.value.filter(a => a.id !== id)
  if (await submitAbilities(newList)) {
    Message.success(tr('channel.ability.removedMsg'))
    fetchAbilities()
  }
  deletingAbilityId.value = null
}

// 新增：健康徽章渲染函数
function renderHealthBadge(record: any) {
  if (record.health_score === null || record.health_score === undefined) {
    return h('div', { style: 'display: flex; align-items: center; gap: 6px' }, [
      h('div', {
        style: 'width: 8px; height: 8px; border-radius: 50%; background: #94a3b8'
      }),
      h('span', { style: 'color: var(--color-text-3); font-size: 13px' }, tr('channel.ability.noHealthData')),
    ])
  }

  const score = Math.round(record.health_score)
  const color = healthColor(score)
  const statusText = score >= 80 ? tr('channel.ability.healthOk') : score >= 50 ? tr('channel.ability.healthDegraded') : tr('channel.ability.healthFault')

  return h('div', { style: 'display: flex; align-items: center; gap: 6px' }, [
    h('div', {
      style: `width: 8px; height: 8px; border-radius: 50%; background: ${color}`
    }),
    h('span', { style: `color: ${color}; font-weight: 500; font-size: 13px` }, statusText),
    h('span', { style: 'color: var(--color-text-3); font-size: 12px; margin-left: 2px' }, `(${score})`),
  ])
}

// 新增：重置模型级健康
async function handleResetModelHealth(record: any) {
  if (resettingHealthModel.value) return
  // 重置成功后 fetchAbilities 会整表覆盖本地数据：先落库防抖中的内联修改，否则会被静默丢弃
  if (abilitySaveTimer && !(await flushAbilitySave())) return
  resettingHealthModel.value = record.model_name
  try {
    await request.post(`/admin/channels/${channelId}/reset-health`, {
      model_name: record.model_name,
    })
    Message.success(tr('channel.ability.modelHealthReset', { model: record.model_name }))
    fetchAbilities()
  } catch {
    // error handled by interceptor
  } finally {
    resettingHealthModel.value = null
  }
}

// === 添加模型能力弹窗 ===
// 交互模型：一条能力 = 一个「平台模型名」（唯一键是 渠道 × 平台模型名），上游模型名只是
// 这一行的属性——可留空（视为同名），也可以让多个平台模型共用同一个上游模型名（上游只
// 暴露一个聚合模型、平台侧按档位或计价拆成多个名字时就是这么配的）。
// 录入有两条路径，都落到同一份清单：① 手输/粘贴平台模型名；②「从上游获取」点选上游模型
// （平台名默认取上游名，保留批量导入的便捷）。列在清单内就地改写，一次提交落库。
const showAddAbilityModal = ref(false)
const modelsList = ref<any[]>([])

// 待添加清单（唯一数据源）：key 只用于行渲染稳定，platform 才是能力唯一键
type PendingAbilityRow = { key: number, platform: string, upstream: string }
const pendingList = ref<PendingAbilityRow[]>([])
let pendingKeySeq = 0
// 标签输入区自绘（不用 AInputTag）：它内部另存一份 tag 状态、不监听外部数组变化，
// 从列表点选/取消时 UI 会滞后一拍。自绘后清单就是唯一数据源。
const tagInputText = ref('')
const tagFieldFocused = ref(false)
const tagInputRef = ref<HTMLInputElement>()

const upstreamModels = ref<{ id: string; owned_by?: string }[]>([])
const upstreamLoading = ref(false)
const upstreamError = ref('')
const upstreamFetched = ref(false)
const upstreamKeyword = ref('')
const upstreamPanelOpen = ref(false)

const existingModelNames = computed(() => new Set(abilitiesData.value.map(a => a.model_name)))
// 已被本渠道某条能力使用的上游模型名（含留空回落成平台名的行）。仅用于上游列表上的
// 「已配置」提示，不表示该上游名不能再被其他平台模型复用——上游名可以一对多。
const existingUpstreamNames = computed(() => new Set(abilitiesData.value.map(a => a.upstream_model || a.model_name)))
// 上游模型名 → 使用它的平台模型名列表。多条能力共用同一上游模型是合法配置
// （上游只暴露一个聚合名、平台侧按档位或计价拆成多个名字），表格据此标「共用 ×N」。
const upstreamUsage = computed(() => {
  const m = new Map<string, string[]>()
  for (const a of abilitiesData.value) {
    const u = a.upstream_model || a.model_name
    const list = m.get(u) || []
    if (!list.includes(a.model_name)) list.push(a.model_name)
    m.set(u, list)
  }
  return m
})
// 表头汇总：有多少条能力挂在「被复用的上游模型」上（同一上游名被 2+ 个平台模型共用）。
// 这是合法且常见的配置（上游只暴露一个聚合名、平台侧按档位拆名），单独点出来避免运营误以为是脏数据。
const upstreamReuseCount = computed(() => {
  const byUpstream = new Map<string, number>()
  for (const a of abilitiesData.value) {
    const u = a.upstream_model || a.model_name
    byUpstream.set(u, (byUpstream.get(u) || 0) + 1)
  }
  let n = 0
  for (const c of byUpstream.values()) if (c > 1) n += c
  return n
})
// 平台模型库（/admin/models/options，含 active + deprecated）里的模型名。上游独有的模型名不在其中，
// 这类模型加了能力也上不了架、算不出价，在弹窗里明确提示而不是默默加进去。
// deprecated 模型网关仍放行（GetModelMapping 只拒 offline），必须算作「已收录」，否则会被误标。
const platformModelNames = computed(() => new Set(modelsList.value.map((m: any) => m.model_id as string)))
const deprecatedModelNames = computed(() => new Set(
  modelsList.value.filter((m: any) => m.status === 'deprecated').map((m: any) => m.model_id as string),
))
// 可用（active）模型名：映射建议与下拉候选只推荐它们，不引导把新渠道挂到已弃用模型上
const activeModelNames = computed(() => new Set(
  modelsList.value.filter((m: any) => m.status !== 'deprecated').map((m: any) => m.model_id as string),
))

// 是否「平台模型库未收录」。模型库列表拿不到时不做判断，
// 否则会把整屏模型误标成未收录。
function isUncataloged(name: string): boolean {
  return modelsList.value.length > 0 && !platformModelNames.value.has(name)
}

// === 模型类别（mdl_models.category，/admin/models/options 响应已含）===
// 规格配置按类别门控：仅 video / image 开放（后端 PUT 同口径拦截），其余类别与
// 未收录模型不展示可配置入口。表单维度也按类别分组（视频专属段对 image 隐藏）。
const modelCategoryMap = computed(() => {
  const m = new Map<string, string>()
  for (const item of modelsList.value) {
    const id = item.model_id as string
    if (id && !m.has(id)) m.set(id, (item.category as string) || '')
  }
  return m
})
function modelCategory(modelName: string): string {
  return modelCategoryMap.value.get(modelName) || ''
}
function capabilityConfigurable(modelName: string): boolean {
  const cat = modelCategory(modelName)
  return cat === 'video' || cat === 'image'
}

function isDeprecatedModel(name: string): boolean {
  return deprecatedModelNames.value.has(name)
}

// 平台模型名下拉候选（AutoComplete 自带按输入过滤）
const platformModelOptions = computed(() => [...activeModelNames.value])

// 上游名不在平台模型库时，推断一个平台统一名作为建议：
// 1) 去掉 vendor/ 前缀后命中（如 openai/gpt-4o → gpt-4o）；
// 2) 最长前缀命中且其后紧跟分隔符（如 gpt-4o-2024-08-06 → gpt-4o；有 gpt-4o-mini 时 gpt-4o-mini-xxx 取更长的 gpt-4o-mini）。
// 只给建议、不自动改写——日期快照版与平台名是否等价要由运营判断。
function suggestPlatformName(name: string): string {
  if (!modelsList.value.length || platformModelNames.value.has(name)) return ''
  const set = activeModelNames.value
  const base = name.includes('/') ? name.slice(name.lastIndexOf('/') + 1) : name
  if (base !== name && set.has(base)) return base
  let best = ''
  for (const id of set) {
    if (id.length > best.length && base.length > id.length && base.startsWith(id) && /[-_.:@]/.test(base[id.length])) best = id
  }
  return best
}

// 清单行状态按平台名判定：平台名是本渠道能力的唯一键；
// 上游名重复是合法的（多个平台模型共用同一上游模型），这里不判重。
// pluginUnsupported 为独立维度（不挤占 status 枚举）：上游模型不在绑定插件
// 支持清单内——与 status 的「平台库收录」判定正交，一行可能同时未收录且不支持。
type PendingRow = { key: number, upstream: string, platform: string, mapped: boolean, status: '' | 'exists' | 'dup' | 'uncataloged' | 'deprecated', suggestion: string, pluginUnsupported: boolean }

const pendingRows = computed<PendingRow[]>(() => {
  // 只统计「本次会新增」的行是否撞名：已存在的行本身会被跳过，不该把同名的另一行也判成重复
  const count = new Map<string, number>()
  for (const r of pendingList.value) {
    if (!r.platform || existingModelNames.value.has(r.platform)) continue
    count.set(r.platform, (count.get(r.platform) || 0) + 1)
  }
  return pendingList.value.map(r => {
    const platform = r.platform.trim()
    const upstream = r.upstream.trim()
    let status: PendingRow['status'] = ''
    if (!platform) status = 'dup' // 平台名清空 = 这行不合法，先用同一状态拦住提交
    else if (existingModelNames.value.has(platform)) status = 'exists'
    else if ((count.get(platform) || 0) > 1) status = 'dup'
    else if (isUncataloged(platform)) status = 'uncataloged'
    else if (isDeprecatedModel(platform)) status = 'deprecated'
    const suggestion = status === 'uncataloged' ? suggestPlatformName(platform) : ''
    const pluginUnsupported = isJSPluginChannel.value && pluginRejectsModel(upstream, platform)
    return { key: r.key, upstream, platform, mapped: !!upstream && upstream !== platform, status, suggestion, pluginUnsupported }
  })
})

const suggestableRows = computed(() => pendingRows.value.filter(r => r.suggestion))
const addableCount = computed(() => pendingRows.value.filter(r => r.status !== 'exists' && r.status !== 'dup').length)
// 平台名清空的行单独给出提示，避免和「平台名重复」混为一谈
const blankRowCount = computed(() => pendingRows.value.filter(r => !r.platform).length)

function applyAllSuggestions() {
  for (const r of suggestableRows.value) setRowPlatform(r.key, r.suggestion)
}

const filteredUpstreamModels = computed(() => {
  const kw = upstreamKeyword.value.trim().toLowerCase()
  if (!kw) return upstreamModels.value
  return upstreamModels.value.filter(m => m.id.toLowerCase().includes(kw))
})

// 上游列表点击语义 = 「以该上游模型新增一条能力」，每次点击都追加一行，从不撤销（撤销用清单里的移除）。
//   · 该上游还没进清单 → 新增一行，平台名默认取上游名（保留批量导入的便捷）
//   · 该上游已在清单里 → 再新增一行，平台名留空待填（这就是「多个平台模型共用同一上游」）
function toggleUpstreamModel(id: string) {
  const reused = upstreamPendingCount(id) > 0
  const key = ++pendingKeySeq
  pendingList.value.push({ key, platform: reused ? '' : id, upstream: id })
  // 平台名待填的行直接把焦点送进输入框，省掉「先找到这一行再点一下」
  if (reused) focusPlatformInput(key)
}

// 平台模型名输入框实例表：新增/复制行后把焦点送到待填的那一行
const platformInputs = new Map<number, any>()
function bindPlatformInput(key: number, el: any) {
  if (el) platformInputs.set(key, el)
  else platformInputs.delete(key)
}
function focusPlatformInput(key: number) {
  nextTick(() => platformInputs.get(key)?.focus?.())
}

// 上游列表上的标记：该上游模型是否已被本渠道的能力占用 / 是否已进待添加清单。
// 「已配置」只是提示可复用，不阻止再加（多个平台名共用同一上游是正常配置）。
function upstreamMatchedBy(id: string): boolean {
  return existingUpstreamNames.value.has(id)
}

function upstreamPendingCount(id: string): number {
  return pendingList.value.filter(r => (r.upstream.trim() || r.platform.trim()) === id).length
}

function isUpstreamPending(id: string): boolean {
  return upstreamPendingCount(id) > 0
}

function setRowPlatform(key: number, value: string) {
  const row = pendingList.value.find(r => r.key === key)
  if (row) row.platform = value || ''
}

// 上游模型名留空表示「与平台模型名相同」，与后端语义一致
function setRowUpstream(key: number, value: string) {
  const row = pendingList.value.find(r => r.key === key)
  if (row) row.upstream = value || ''
}

// 新增行：手输/粘贴进来的名字塞进「平台模型名」，上游名默认同名。
// 带 "/" 的名字（vendor/model 形态）更像上游叫法，留在上游列、平台列交给运营或建议。
function addPendingNames(raw: string): number {
  let added = 0
  for (const piece of raw.split(/[\s,，;；、]+/)) {
    const name = piece.trim()
    if (!name || pendingList.value.some(r => r.platform.trim() === name)) continue
    pendingList.value.push({ key: ++pendingKeySeq, platform: name, upstream: name })
    added++
  }
  return added
}

function commitTagInput() {
  const text = tagInputText.value
  if (!text.trim()) return
  tagInputText.value = ''
  if (!addPendingNames(text)) Message.warning(tr('channel.addAbility.alreadyPending'))
}

function handleTagInputKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter') {
    e.preventDefault()
    commitTagInput()
  }
}

function handleTagPaste(e: ClipboardEvent) {
  const text = e.clipboardData?.getData('text') || ''
  // 单个名字走默认输入行为，含分隔符才接管，避免破坏手工逐字输入
  if (!/[\s,，;；、]/.test(text.trim())) return
  e.preventDefault()
  addPendingNames(text)
}

function removePendingRow(key: number) {
  pendingList.value = pendingList.value.filter(r => r.key !== key)
}

// 「再复制一行」：以同一上游模型新增一条能力，平台名清空等运营填。
// 把「多个本地模型映射到同一上游模型」从隐式技巧变成一眼可见的按钮。
function duplicatePendingRow(row: PendingRow) {
  const copy: PendingAbilityRow = { key: ++pendingKeySeq, platform: '', upstream: row.upstream || row.platform }
  const idx = pendingList.value.findIndex(r => r.key === row.key)
  pendingList.value.splice(idx + 1, 0, copy)
  focusPlatformInput(copy.key)
}

function focusTagInput() {
  tagInputRef.value?.focus()
}

// 失焦时把已输入的文本提交掉：用户输完直接点「确定」不会丢
function handleTagInputBlur() {
  tagFieldFocused.value = false
  commitTagInput()
}

async function loadUpstreamModels(silent = false) {
  upstreamLoading.value = true
  upstreamError.value = ''
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/upstream_models`, { _suppressErrorMsg: silent } as any)
    const data = res.data?.data || res.data
    upstreamModels.value = data?.list || []
    upstreamFetched.value = true
    if (!upstreamModels.value.length) upstreamError.value = tr('channel.addAbility.upstreamEmpty')
  } catch (e: any) {
    upstreamModels.value = []
    upstreamFetched.value = true
    upstreamError.value = e?.response?.data?.message || e?.message || tr('channel.addAbility.upstreamFailed')
  } finally {
    upstreamLoading.value = false
  }
}

// 「从渠道获取」按钮：首次点击才发请求，再次点击收起列表（不重复打上游）
async function toggleUpstreamPanel() {
  if (upstreamPanelOpen.value) {
    upstreamPanelOpen.value = false
    return
  }
  upstreamPanelOpen.value = true
  if (upstreamFetched.value) return
  await loadUpstreamModels(true)
}

function clearPendingModels() {
  pendingList.value = []
}

function resetAddAbility() {
  clearPendingModels()
  tagInputText.value = ''
  upstreamKeyword.value = ''
  upstreamError.value = ''
  upstreamFetched.value = false
  upstreamModels.value = []
  upstreamPanelOpen.value = false
}

// 拉取 active + deprecated 模型（不分页接口 /admin/models/options），
// 用来判断「平台模型库是否已收录」并给出未收录 / 已弃用提示。offline 不拉：网关对其按不存在处理。
async function fetchModels() {
  try {
    const res: any = await request.get('/admin/models/options', { params: { status: 'active,deprecated' } })
    modelsList.value = res.data?.data?.list || res.data?.list || []
  } catch { modelsList.value = [] }
}

function openAddAbilityModal() {
  resetAddAbility()
  showAddAbilityModal.value = true
  fetchModels()
  // JS 渠道顺带刷新插件支持清单：插件配置（modelsFromConfig 扩展）/ 版本激活可能
  // 在页面打开期间变化，清单不新鲜会让「插件不支持」判定漏报
  loadPluginSupportedModels()
}

async function handleAddAbility(done: (closed: boolean) => void) {
  if (addingAbility.value) return false
  // 输入框里还没回车的文本也算进来，用户输完直接点「确定」不会丢
  commitTagInput()
  const rows = pendingRows.value
  if (!rows.length) { Message.warning(tr('channel.addAbility.noRows')); return false }
  if (blankRowCount.value) { Message.warning(tr('channel.addAbility.blankPlatform')); return false }
  if (rows.some(r => r.status === 'dup')) { Message.warning(tr('channel.addAbility.dupPlatform')); return false }

  // upstream_model 显式写入（留空同样会被后端当作「同名」，但写全便于之后回表核对）。
  // 多条能力共用同一个上游模型是合法的：唯一键是「渠道 × 平台模型名」。
  const additions = rows
    .filter(r => r.status !== 'exists')
    .map(r => ({ model_name: r.platform, upstream_model: r.upstream || r.platform, enabled: true, cost_ratio: 1 }))
  if (!additions.length) { Message.warning(tr('channel.addAbility.allExists')); return false }

  // 合并前提是本地基线是最新值：先落库防抖中的内联修改
  if (abilitySaveTimer && !(await flushAbilitySave())) return false

  const skipped = rows.length - additions.length
  addingAbility.value = true
  try {
    if (await submitAbilities([...abilitiesData.value, ...additions])) {
      Message.success(
        skipped > 0
          ? tr('channel.addAbility.addedWithSkipped', { added: String(additions.length), skipped: String(skipped) })
          : tr('channel.addAbility.added', { count: String(additions.length) }),
      )
      done(true)
      resetAddAbility()
      fetchAbilities()
    }
    return false
  } finally {
    addingAbility.value = false
  }
}

// === Tab 3: Health Trend ===
const trendLoading = ref(false)
const trendData = ref<any[]>([])
const trendHours = ref(24)
let trendChart: echarts.ECharts | null = null
let resizeTimer: ReturnType<typeof setTimeout> | null = null

function onWindowResize() {
  if (resizeTimer) clearTimeout(resizeTimer)
  resizeTimer = setTimeout(() => {
    trendChart?.resize()
  }, 200)
}

async function fetchHealthTrend() {
  trendLoading.value = true
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/health_trend`, { params: { hours: trendHours.value } })
    trendData.value = res.data?.data?.points || res.data?.points || []
    nextTick(() => renderTrendChart())
  } catch { trendData.value = [] } finally { trendLoading.value = false }
}

function renderTrendChart() {
  const el = document.getElementById('health-trend-chart')
  if (!el) return
  if (!trendChart) {
    trendChart = echarts.init(el, chartTheme.value)
  }
  if (trendData.value.length === 0) {
    trendChart.clear()
    return
  }
  const times = trendData.value.map((p: any) => p.snapshot_at)
  const scores = trendData.value.map((p: any) => Math.round(Number(p.health_score) || 0))
  const latencies = trendData.value.map((p: any) => Math.round(Number(p.latency_ms) || 0))
  trendChart.setOption({
    // 健康度、延迟统一取整展示
    tooltip: { trigger: 'axis', valueFormatter: (value: any) => String(Math.round(Number(value) || 0)) },
    legend: { data: [tr('channel.trend.health'), tr('channel.trend.latency')], bottom: 0 },
    grid: { left: 50, right: 50, top: 30, bottom: 45 },
    xAxis: { type: 'category', data: times, axisLabel: { fontSize: 11 } },
    yAxis: [
      { type: 'value', name: tr('channel.trend.health'), min: 0, max: 100, splitLine: { show: false } },
      { type: 'value', name: tr('channel.trend.latency'), min: 0, splitLine: { show: false } },
    ],
    series: [
      {
        name: tr('channel.trend.health'), type: 'line', data: scores, smooth: true, showSymbol: false, lineStyle: { width: 2 },
        itemStyle: { color: '#10b981' },
        areaStyle: { color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
          { offset: 0, color: 'rgba(16,185,129,0.3)' },
          { offset: 1, color: 'rgba(16,185,129,0.02)' },
        ]) },
        markLine: { silent: true, data: [{ yAxis: 50, lineStyle: { color: '#f59e0b', type: 'dashed' } }] },
      },
      {
        name: tr('channel.trend.latency'), type: 'bar', yAxisIndex: 1, data: latencies, barWidth: 4,
        itemStyle: { color: 'rgba(99,102,241,0.25)', borderRadius: [2, 2, 0, 0] },
      },
    ],
  })
}

function handleTrendHoursChange(val: string | number | boolean) {
  trendHours.value = Number(val)
  fetchHealthTrend()
}

// === Tab 4: Debug Logs（渠道调试日志） ===
const debugLogs = ref<any[]>([])
const debugLoading = ref(false)
const debugPage = ref(1)
const debugPageSize = 20
const debugTotal = ref(0)
const debugFilter = reactive({
  request_id: '',
  model_name: '',
  only_error: false,
  dateRange: undefined as string[] | undefined,
})
const debugStats = ref<{ total: number; total_bytes: number; oldest_at: string } | null>(null)
const debugSwitchLoading = ref(false)

// 详情抽屉
const showDebugDetail = ref(false)
const debugDetailLoading = ref(false)
const debugDetail = ref<any>(null)

function formatBytes(n: number | null | undefined): string {
  if (n === null || n === undefined) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

async function fetchDebugStats() {
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/debug-logs/stats`)
    debugStats.value = res.data?.data || null
  } catch {
    debugStats.value = null
  }
}

async function fetchDebugLogs() {
  debugLoading.value = true
  try {
    const params: Record<string, any> = { page: debugPage.value, page_size: debugPageSize }
    if (debugFilter.request_id) params.request_id = debugFilter.request_id
    if (debugFilter.model_name) params.model_name = debugFilter.model_name
    if (debugFilter.only_error) params.only_error = true
    if (debugFilter.dateRange && debugFilter.dateRange.length === 2) {
      params.start_date = debugFilter.dateRange[0]
      params.end_date = debugFilter.dateRange[1]
    }
    const res: any = await request.get(`/admin/channels/${channelId}/debug-logs`, { params })
    const raw = res.data?.data
    debugLogs.value = Array.isArray(raw?.list) ? raw.list : []
    debugTotal.value = raw?.total || 0
  } catch {
    debugLogs.value = []
    debugTotal.value = 0
  } finally {
    debugLoading.value = false
  }
  fetchDebugStats()
}

function handleDebugFilter() {
  debugPage.value = 1
  fetchDebugLogs()
}

function resetDebugFilter() {
  debugFilter.request_id = ''
  debugFilter.model_name = ''
  debugFilter.only_error = false
  debugFilter.dateRange = undefined
  debugPage.value = 1
  fetchDebugLogs()
}

function handleDebugPageChange(page: number) {
  debugPage.value = page
  fetchDebugLogs()
}

// 调试开关：乐观更新 + 失败回滚
async function toggleDebugLog(value: string | number | boolean) {
  const enabled = Boolean(value)
  if (!detail.value) return
  debugSwitchLoading.value = true
  try {
    await request.put(`/admin/channels/${channelId}`, { debug_log_enabled: enabled })
    detail.value.debug_log_enabled = enabled
    Message.success(enabled ? tr('channel.debug.enabledMsg') : tr('channel.debug.disabledMsg'))
    fetchDetail()
  } catch {
    // 失败保持原状态，interceptor 已提示
  } finally {
    debugSwitchLoading.value = false
  }
}

async function openDebugDetail(row: any) {
  showDebugDetail.value = true
  debugDetailLoading.value = true
  debugDetail.value = null
  try {
    const res: any = await request.get(`/admin/channels/${channelId}/debug-logs/${row.id}`)
    debugDetail.value = res.data?.data || null
  } catch {
    debugDetail.value = null
  } finally {
    debugDetailLoading.value = false
  }
}

async function deleteDebugLog(row: any) {
  try {
    await request.delete(`/admin/channels/${channelId}/debug-logs/${row.id}`)
    Message.success(tr('channel.debug.deleted'))
    fetchDebugLogs()
  } catch {
    // error handled by interceptor
  }
}

async function clearDebugLogs() {
  try {
    await request.delete(`/admin/channels/${channelId}/debug-logs`)
    Message.success(tr('channel.debug.cleared'))
    fetchDebugLogs()
  } catch {
    // error handled by interceptor
  }
}

// 详情四段定义（标题/字段前缀），供抽屉 collapse 渲染
const debugSegments = computed(() => {
  const d = debugDetail.value
  if (!d) return []
  const seg = (prefix: string, title: string) => {
    const headers = d[`${prefix}_headers`]
    const ct = headers?.['Content-Type'] || headers?.['content-type'] || ''
    return {
      key: prefix,
      title,
      headers,
      body: d[`${prefix}_body`] || '',
      encoding: d[`${prefix}_encoding`] || 'plain',
      bytes: d[`${prefix}_bytes`],
      contentType: ct,
      // base64 且内容类型为图片时可预览（JSON 内嵌 b64 图片不自动预览，可复制后查看）
      imageUri: d[`${prefix}_encoding`] === 'base64' && ct.startsWith('image/')
        ? `data:${ct};base64,${d[`${prefix}_body`]}` : '',
      bodyText: d[`${prefix}_encoding`] === 'base64' ? '' : prettyJson(d[`${prefix}_body`]),
    }
  }
  return [
    seg('client_req', tr('channel.debug.segClientReq')),
    seg('upstream_req', tr('channel.debug.segUpstreamReq')),
    seg('upstream_resp', tr('channel.debug.segUpstreamResp')),
    seg('client_resp', tr('channel.debug.segClientResp')),
  ]
})

function prettyJson(body: string): string {
  if (!body) return ''
  try { return JSON.stringify(JSON.parse(body), null, 2) } catch { return body }
}

// === 调试目标过滤（租户 → 成员 → 密钥 联动，全部用 ID，不选 = 不限） ===
interface DebugSelectOption { label: string; value: number }
const debugTarget = reactive({
  tenantId: null as number | null,
  userId: null as number | null,
  apiKeyId: null as number | null,
})
const debugTenantOptions = ref<DebugSelectOption[]>([])
const debugUserOptions = ref<DebugSelectOption[]>([])
const debugKeyOptions = ref<DebugSelectOption[]>([])
const debugTargetSaving = ref(false)
const debugTargetLoaded = ref(false)

// mergeOptions 合并下拉选项并去重，保留已选中项避免回显丢失
function mergeOptions(target: { value: DebugSelectOption[] }, incoming: DebugSelectOption[]) {
  const map = new Map(target.value.map(o => [o.value, o]))
  for (const o of incoming) map.set(o.value, o)
  target.value = Array.from(map.values())
}

async function searchDebugTenants(keyword: string) {
  try {
    const res: any = await request.get('/admin/tenants/select', { params: { keyword: keyword || '', page_size: 50 } })
    const list = res.data?.data?.list || []
    mergeOptions(debugTenantOptions, list.map((t: any) => ({ label: tr('channel.debug.tenantOption', { name: t.name, code: t.code }), value: t.id })))
  } catch {
    // error handled by interceptor
  }
}

async function loadDebugUsers(tenantId: number) {
  try {
    const res: any = await request.get('/admin/members', { params: { tenant_id: tenantId, page_size: 200 } })
    const list = res.data?.data?.list || []
    debugUserOptions.value = list.map((m: any) => ({
      label: m.display_name && m.display_name !== m.username ? tr('channel.debug.userOption', { name: m.display_name, username: m.username }) : m.username,
      value: m.id,
    }))
  } catch {
    debugUserOptions.value = []
  }
}

async function loadDebugKeys(tenantId: number, userId: number | null) {
  try {
    const params: Record<string, any> = { page_size: 200 }
    if (userId) params.user_id = userId
    const res: any = await request.get(`/admin/tenants/${tenantId}/api-keys/select`, { params })
    const list = res.data?.data?.list || []
    debugKeyOptions.value = list.map((k: any) => ({
      label: tr('channel.debug.keyOption', {
        name: k.name || tr('channel.debug.unnamed'),
        prefix: k.key_prefix,
        status: k.status && k.status !== 'active' ? tr('channel.debug.keyDisabled') : '',
      }),
      value: k.id,
    }))
  } catch {
    debugKeyOptions.value = []
  }
}

function handleDebugTenantChange(v: any) {
  debugTarget.tenantId = v ?? null
  // 级联清空下游选择与选项
  debugTarget.userId = null
  debugTarget.apiKeyId = null
  debugUserOptions.value = []
  debugKeyOptions.value = []
  if (debugTarget.tenantId) {
    loadDebugUsers(debugTarget.tenantId)
    loadDebugKeys(debugTarget.tenantId, null)
  }
}

function handleDebugUserChange(v: any) {
  debugTarget.userId = v ?? null
  debugTarget.apiKeyId = null
  if (debugTarget.tenantId) loadDebugKeys(debugTarget.tenantId, debugTarget.userId)
}

async function saveDebugTarget() {
  debugTargetSaving.value = true
  try {
    await request.put(`/admin/channels/${channelId}`, {
      debug_log_tenant_id: debugTarget.tenantId || 0,
      debug_log_user_id: debugTarget.userId || 0,
      debug_log_api_key_id: debugTarget.apiKeyId || 0,
    })
    Message.success(tr('channel.debug.filterSaved'))
    fetchDetail()
  } catch {
    // error handled by interceptor
  } finally {
    debugTargetSaving.value = false
  }
}

// initDebugTarget 进入调试 tab 时回显已保存的过滤条件（解析名称，查不到显示 #ID）
async function initDebugTarget() {
  if (debugTargetLoaded.value || !detail.value) return
  debugTargetLoaded.value = true
  searchDebugTenants('')
  const t = detail.value.debug_log_tenant_id || 0
  const u = detail.value.debug_log_user_id || 0
  const k = detail.value.debug_log_api_key_id || 0
  if (!t && !u && !k) return
  debugTarget.tenantId = t || null
  debugTarget.userId = u || null
  debugTarget.apiKeyId = k || null
  if (!t) return
  // 回显租户名称
  try {
    const res: any = await request.get(`/admin/tenants/${t}`)
    const item = res.data?.data || res.data
    if (item?.name) debugTenantOptions.value = [{ label: tr('channel.debug.tenantOption', { name: item.name, code: item.code || '' }), value: t }]
  } catch {
    debugTenantOptions.value = [{ label: tr('channel.debug.tenantFallback', { id: String(t) }), value: t }]
  }
  await Promise.all([loadDebugUsers(t), loadDebugKeys(t, u || null)])
  // 成员/密钥可能翻页外或已删除，兜底显示 #ID
  if (u && !debugUserOptions.value.some(o => o.value === u)) {
    debugUserOptions.value.unshift({ label: tr('channel.debug.memberFallback', { id: String(u) }), value: u })
  }
  if (k && !debugKeyOptions.value.some(o => o.value === k)) {
    debugKeyOptions.value.unshift({ label: tr('channel.debug.keyFallback', { id: String(k) }), value: k })
  }
}

// 复制到剪切板（含非安全上下文降级）
function copyText(text: string, label = tr('channel.test.content')) {
  if (!text) { Message.warning(tr('channel.test.copyEmpty')); return }
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(text).then(() => {
      Message.success(tr('channel.test.copied', { label }))
    }).catch(() => {
      Message.error(tr('channel.test.copyFailed'))
    })
    return
  }
  // 剪切板 API 不可用（如非 HTTPS 环境），降级 execCommand
  const ta = document.createElement('textarea')
  ta.value = text
  ta.style.position = 'fixed'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  ta.select()
  const ok = document.execCommand('copy')
  document.body.removeChild(ta)
  if (ok) Message.success(tr('channel.test.copied', { label }))
  else Message.error(tr('channel.test.copyFailed'))
}

// 段体复制：base64 段展示的只是提示文案，复制完整原始内容（base64 串）
function copySegBody(seg: { body: string; bodyText: string; encoding: string }) {
  copyText(seg.encoding === 'base64' ? seg.body : seg.bodyText, tr('channel.test.content'))
}

// 协议转换信息解析（JSONB 列可能以字符串返回）
function parseConversion(v: any): any {
  if (!v) return null
  if (typeof v === 'string') {
    try { return JSON.parse(v) } catch { return null }
  }
  return v
}

const debugBridgeLabels: Record<string, string> = {
  responses_api: tr('channel.debug.bridgeResponsesApi'),
  responses_direct: tr('channel.debug.bridgeResponsesDirect'),
  pass_through: tr('channel.debug.bridgePassThrough'),
}

// 列表紧凑展示：openai→claude（同构时单值）
function conversionShort(v: any): string {
  const c = parseConversion(v)
  if (!c) return ''
  if (!c.client_format || !c.upstream_format) return ''
  return c.client_format === c.upstream_format ? c.client_format : `${c.client_format}→${c.upstream_format}`
}

// 详情元信息条目（右侧统一带复制按钮）
const debugMetaItems = computed(() => {
  const d = debugDetail.value
  if (!d) return []
  const items: { label: string; value: string; span?: number; color?: string; mono?: boolean }[] = [
    { label: 'Request ID', value: d.request_id || '' },
    { label: tr('monitor.col.time'), value: String(d.created_at || '') },
    { label: tr('monitor.col.model'), value: d.model_name || '' },
    { label: tr('channel.trace.upstreamModel'), value: d.upstream_model || '' },
    { label: tr('channel.debug.relayMode'), value: d.relay_mode || '' },
    { label: tr('channel.debug.inboundPath'), value: d.inbound_path || '' },
    { label: tr('channel.debug.attemptRound'), value: `#${d.retry_index}${d.is_final ? tr('channel.debug.final') : tr('channel.debug.intermediate')}` },
    { label: tr('channel.debug.streamLabel'), value: d.is_stream ? tr('channel.debug.stream') : tr('channel.debug.unstream') },
    { label: tr('channel.debug.upstreamStatus'), value: d.upstream_status_code ? String(d.upstream_status_code) : '', color: statusCodeColor(d.upstream_status_code) },
    { label: tr('channel.debug.clientStatus'), value: d.client_status_code ? String(d.client_status_code) : '', color: statusCodeColor(d.client_status_code) },
    { label: tr('channel.debug.upstreamLatency'), value: d.upstream_latency_ms != null ? `${d.upstream_latency_ms}ms` : '' },
    {
      label: tr('channel.debug.totalFirstToken'),
      value: `${d.total_latency_ms != null ? `${d.total_latency_ms}ms` : '-'} / ${d.first_token_ms != null ? `${d.first_token_ms}ms` : '-'}`,
    },
    { label: tr('channel.debug.upstreamUrl'), value: d.upstream_url || '', span: 2, mono: true },
  ]
  // 协议转换条目：openai → claude（桥接方式 + 完整链路）
  const conv = parseConversion(d.conversion)
  if (conv && (conv.client_format || conv.upstream_format)) {
    let convValue = `${conv.client_format || '-'} → ${conv.upstream_format || '-'}`
    if (conv.bridge) convValue += tr('channel.debug.bridgeWrap', { bridge: debugBridgeLabels[conv.bridge] || conv.bridge })
    if (Array.isArray(conv.chain) && conv.chain.length > 2) convValue += tr('channel.debug.chainSuffix', { chain: conv.chain.join(' → ') })
    items.push({ label: tr('channel.debug.conversion'), value: convValue, span: 2 })
  }
  if (d.error) {
    items.push({ label: tr('channel.trace.colError'), value: d.error, span: 2, color: '#f53f3f' })
  }
  return items
})

const debugColumns: TableColumnData[] = [
  { title: tr('monitor.col.time'), dataIndex: 'created_at', width: 165, render: ({ record }) => h('span', { style: 'font-size:12px' }, String(record.created_at || '').replace('T', ' ').slice(0, 19)) },
  { title: tr('monitor.col.model'), dataIndex: 'model_name', width: 160, ellipsis: true, tooltip: true },
  {
    title: tr('channel.debug.colAttempt'), dataIndex: 'retry_index', width: 75,
    render: ({ record }) => h(Tag, {
      color: record.is_final ? 'green' : 'orange', size: 'small',
    }, { default: () => `#${record.retry_index}${record.is_final ? tr('channel.debug.finalShort') : ''}` }),
  },
  {
    title: tr('channel.debug.colStream'), dataIndex: 'is_stream', width: 60,
    render: ({ record }) => h(Tag, { size: 'small' }, { default: () => record.is_stream ? tr('channel.debug.streamShort') : tr('channel.debug.unstreamShort') }),
  },
  {
    title: tr('channel.debug.colUpstream'), dataIndex: 'upstream_status_code', width: 65,
    render: ({ record }) => h('span', { style: statusCodeColor(record.upstream_status_code) }, record.upstream_status_code || '—'),
  },
  {
    title: tr('channel.debug.colClient'), dataIndex: 'client_status_code', width: 65,
    render: ({ record }) => h('span', { style: statusCodeColor(record.client_status_code) }, record.client_status_code || '—'),
  },
  { title: tr('channel.debug.upstreamLatency'), dataIndex: 'upstream_latency_ms', width: 85, render: ({ record }) => record.upstream_latency_ms != null ? `${record.upstream_latency_ms}ms` : '-' },
  {
    title: tr('channel.debug.conversion'), width: 125,
    render: ({ record }) => {
      const txt = conversionShort(record.conversion)
      if (!txt) return '-'
      return h(Tag, { size: 'small', color: 'arcoblue' }, { default: () => txt })
    },
  },
  { title: tr('channel.debug.colTotalLatency'), dataIndex: 'total_latency_ms', width: 85, render: ({ record }) => record.total_latency_ms != null ? `${record.total_latency_ms}ms` : '-' },
  {
    title: tr('channel.debug.colPayload'), width: 150,
    render: ({ record }) => h('span', { style: 'font-size:12px;color:var(--color-text-3)' },
      `①${formatBytes(record.client_req_body_size)} ②${formatBytes(record.upstream_req_body_size)} ③${formatBytes(record.upstream_resp_body_size)} ④${formatBytes(record.client_resp_body_size)}`),
  },
  {
    title: tr('channel.trace.colError'), dataIndex: 'error', ellipsis: true, tooltip: true, width: 140,
    render: ({ record }) => record.error ? h('span', { style: 'color:#f53f3f;font-size:12px' }, record.error) : '-',
  },
  {
    title: tr('monitor.col.actions'), width: 120, fixed: 'right',
    render: ({ record }) =>
      h('div', { style: 'display:flex;gap:6px' }, [
        h(Button, { size: 'mini', type: 'outline', onClick: () => openDebugDetail(record) }, { default: () => tr('channel.action.detail') }),
        h(Button, { size: 'mini', status: 'danger', type: 'text', onClick: () => deleteDebugLog(record) }, { default: () => tr('monitor.action.del') }),
      ]),
  },
]

function statusCodeColor(code: number | null | undefined): string {
  if (!code) return 'color:var(--color-text-3)'
  if (code >= 200 && code < 300) return 'color:#00b42a;font-weight:600'
  if (code >= 400 && code < 500) return 'color:#ff7d00;font-weight:600'
  return 'color:#f53f3f;font-weight:600'
}

onBeforeUnmount(() => {
  window.removeEventListener('resize', onWindowResize)
  window.removeEventListener('beforeunload', onBeforeUnloadGuard)
  if (resizeTimer) clearTimeout(resizeTimer)
  // 组件卸载（路由离开已被 onBeforeRouteLeave 拦截确认过）：防抖等待中的修改无法再
  // 保存，只能取消定时器；确认弹窗里选「离开」的用户已知晓放弃修改
  if (abilitySaveTimer) clearTimeout(abilitySaveTimer)
  if (trendChart) { trendChart.dispose(); trendChart = null }
})

// 刷新/关闭浏览器前强制刷写防抖中的能力修改——beforeunload 的确认弹窗由浏览器接管
function onBeforeUnloadGuard(e: BeforeUnloadEvent) {
  if (!hasUnsavedAbilities.value) return
  flushAbilitySave()
  // returnValue 赋非空值触发浏览器原生的「离开此页面？」确认，给刷写留出时间
  e.preventDefault()
  e.returnValue = ''
}

window.addEventListener('beforeunload', onBeforeUnloadGuard)

// 离开路由前：防抖中的能力修改先刷写（等待完成）；仍在保存或刷写失败时弹确认，避免静默丢失
onBeforeRouteLeave(async () => {
  if (!hasUnsavedAbilities.value && !abilitySaveTimer) return true
  if (abilitySaveTimer) {
    const ok = await flushAbilitySave()
    if (ok) return true
  }
  return window.confirm(tr('channel.ability.leaveConfirm'))
})

function onTabChange(key: string) {
  // 切走能力 Tab 时把防抖中的修改立即落库，避免用户以为已保存
  if (activeTab.value === 'abilities' && key !== 'abilities' && abilitySaveTimer) flushAbilitySave()
  if (key === 'abilities' && abilitiesData.value.length === 0) fetchAbilities()
  // 模型类别随能力表加载（/admin/models/options 响应已含 category）：
  // 「规格配置」入口按类别门控（仅 video/image），未收录禁用
  if (key === 'abilities' && modelsList.value.length === 0) fetchModels()
  if (key === 'health_trend' && trendData.value.length === 0) fetchHealthTrend()
  if (key === 'debug_logs') {
    if (debugLogs.value.length === 0) fetchDebugLogs()
    initDebugTarget()
  }
}

// === Update Key ===
const showUpdateKeyModal = ref(false)
const newApiKey = ref('')
const updateKeyLoading = ref(false)

async function handleUpdateKey(done: () => void) {
  if (!newApiKey.value) { Message.warning(tr('channel.keyUpdate.required')); return }
  updateKeyLoading.value = true
  try {
    await request.put(`/admin/channels/${channelId}`, { api_key: newApiKey.value })
    Message.success(tr('channel.keyUpdate.success'))
    done()
    newApiKey.value = ''
    fetchDetail()
  } catch { return false } finally { updateKeyLoading.value = false }
}

// === Clone Channel ===
const showCloneModal = ref(false)
const cloneLoading = ref(false)
const cloneForm = reactive({ name: '', api_key: '' })

function openCloneModal() {
  cloneForm.name = ''
  cloneForm.api_key = ''
  showCloneModal.value = true
}

async function handleClone(done: () => void) {
  if (!cloneForm.api_key) { Message.warning(tr('channel.create.keyRequired')); return }
  cloneLoading.value = true
  try {
    const res: any = await request.post(`/admin/channels/${channelId}/clone`, cloneForm)
    const newId = res.data?.data?.id || res.data?.id
    Message.success(tr('channel.clone.success'))
    done()
    router.push({ name: 'AdminChannelDetail', params: { id: newId } })
  } catch { return false } finally { cloneLoading.value = false }
}

onMounted(() => {
  fetchDetail()
  window.addEventListener('resize', onWindowResize)
})

function formatHeaders(headers: Record<string, string>): string {
  if (!headers) return ''
  return Object.entries(headers).map(([k, v]) => `${k}: ${v}`).join('\n')
}
</script>

<template>
  <div class="channel-detail-page">
    <PageHeader :title="detail ? detail.name : $t('route.channelDetail')" :description="detail ? `${detail.type_name} · ID: ${detail.id}` : ''">
      <template #actions>
        <ASpace>
          <AButton @click="goBack">{{ $t('channel.detail.backToList') }}</AButton>
          <AButton type="outline" @click="openCloneModal">{{ $t('channel.detail.clone') }}</AButton>
          <template v-if="detail">
            <Popconfirm v-if="detail.status === 'active'" :content="$t('channel.detail.confirmDisable')" @ok="updateStatus('disabled')">
              <AButton status="warning">{{ $t('monitor.state.disabled') }}</AButton>
            </Popconfirm>
            <Popconfirm v-if="detail.status === 'disabled'" :content="$t('channel.list.confirmEnable')" @ok="updateStatus('active')">
              <AButton status="success">{{ $t('monitor.state.enabled') }}</AButton>
            </Popconfirm>
            <Popconfirm :content="$t('channel.detail.confirmDelete')" @ok="deleteChannel">
              <AButton status="danger">{{ $t('channel.detail.deleteChannel') }}</AButton>
            </Popconfirm>
          </template>
        </ASpace>
      </template>
    </PageHeader>

    <ASpin :loading="loading" class="w-full">
      <template v-if="detail">
        <ATabs v-model:active-key="activeTab" @change="onTabChange">
          <!-- Tab 1: Basic Info -->
          <ATabPane key="info" :title="$t('channel.create.stepBasic')">
            <ACard :bordered="false" class="mb-4" :title="$t('channel.detail.infoTitle')">
              <template #extra>
                <AButton type="outline" size="small" @click="openEditModal">{{ $t('monitor.action.edit') }}</AButton>
              </template>
              <ADescriptions :column="2" bordered size="medium">
                <ADescriptionsItem label="ID">{{ detail.id }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.name')">{{ detail.name }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.providerType')">
                  <ATag size="small">{{ detail.type_name }}</ATag>
                  <ATag v-if="detail.type === 43 && detail.plugin_key" size="small" color="cyan" style="margin-left: 6px">
                    {{ detail.plugin_key }}
                  </ATag>
                  <ATag v-else-if="detail.type === 43" size="small" color="orangered" style="margin-left: 6px">{{ $t('channel.list.noPluginBound') }}</ATag>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.status.label')">
                  <ATag :color="statusTagColor[detail.status]" size="small">{{ statusLabel[detail.status] || detail.status }}</ATag>
                </ADescriptionsItem>
                <ADescriptionsItem label="Base URL" :span="2">
                  <code style="font-size: 13px; word-break: break-all;">{{ detail.base_url || '-' }}</code>
                </ADescriptionsItem>
                <ADescriptionsItem v-if="hasEndpointOverrides" :label="$t('channel.create.endpointOverride')" :span="2">
                  <div style="display:flex;flex-direction:column;gap:2px">
                    <code v-for="f in overriddenEndpoints" :key="f.key" style="font-size: 13px; word-break: break-all;">
                      {{ f.label }} → {{ f.path }}
                    </code>
                  </div>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.priority')">{{ detail.priority }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.weight')">{{ detail.weight }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.maxConcurrency')">
                  <span v-if="detail.max_concurrency > 0">{{ detail.max_concurrency }}</span>
                  <span v-else style="color: var(--ta-text-tertiary)">{{ $t('channel.detail.auto') }}</span>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.tier')">
                  <ATag :color="tierTagColor[detail.tier] || 'gray'" size="small">{{ tierLabel[detail.tier] || detail.tier || '-' }}</ATag>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.strictCapacity')">
                  <ATag v-if="detail.strict_capacity" color="purple" size="small">fail-closed</ATag>
                  <span v-else>-</span>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.list.colHealth')">
                  <span v-if="detail.health_score != null" :style="{ color: healthColor(detail.health_score), fontWeight: 600 }">
                    {{ detail.health_score.toFixed(0) }}
                  </span>
                  <span v-else style="color: var(--ta-text-tertiary)">N/A</span>
                  <!-- 渠道分是各模型均值，单个模型全挂会被摊薄；最差项低于健康档时点名 -->
                  <span
                    v-if="detail.status === 'active' && detail.worst_model && detail.worst_model_score != null && detail.worst_model_score < 80"
                    :style="{ marginLeft: '8px', color: healthColor(detail.worst_model_score), fontSize: '12px' }"
                  >
                    ⚠ {{ $t('channel.detail.worstModelInline', { model: detail.worst_model, score: detail.worst_model_score.toFixed(0) }) }}
                  </span>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.list.colBreaker')">
                  <!-- disabled / testing 渠道不在目录快照中，熔断状态无意义，置灰展示 -->
                  <template v-if="detail.status === 'active'">
                    <ATag :color="breakerTagColor[detail.breaker_state ?? 0]" size="small">
                      {{ breakerLabel[detail.breaker_state ?? 0] }}
                    </ATag>
                    <span v-if="(detail.breaker_models ?? 0) > 0" style="margin-left: 6px; color: #f59e0b; font-size: 12px; font-weight: 600">
                      {{ $t('channel.detail.modelsAffected', { count: detail.breaker_models }) }}
                    </span>
                  </template>
                  <span v-else style="color: var(--ta-text-tertiary)">—</span>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.create.useProxy')">
                  <ATag v-if="detail.use_proxy" color="arcoblue" size="small">{{ $t('channel.detail.proxyOn') }}</ATag>
                  <span v-else>-</span>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.searchMapping')">
                  <ATooltip :content="$t('channel.detail.searchMappingTip')">
                    <ATag v-if="detail.web_search_to_google_search" color="arcoblue" size="small">googleSearch</ATag>
                    <span v-else>-</span>
                  </ATooltip>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.createdAt')">{{ detail.created_at }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.updatedAt')">{{ detail.updated_at }}</ADescriptionsItem>
                <ADescriptionsItem v-if="detail.remark" :label="$t('channel.create.remark')" :span="2">{{ detail.remark }}</ADescriptionsItem>
              </ADescriptions>
            </ACard>

            <ACard :bordered="false" class="mb-4" title="API Key">
              <ADescriptions :column="2" bordered size="medium">
                <ADescriptionsItem :label="$t('channel.detail.keyName')">{{ detail.key_name || 'default' }}</ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.keyType')">
                  <ATag size="small">{{ detail.key_type === 'oauth' ? 'OAuth' : 'API Key' }}</ATag>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.keyStatus')">
                  <ATag :color="detail.key_status === 'active' ? 'green' : 'orangered'" size="small">
                    {{ detail.key_status === 'active' ? $t('channel.list.breakerNormal') : detail.key_status || 'N/A' }}
                  </ATag>
                </ADescriptionsItem>
                <ADescriptionsItem :label="$t('channel.detail.keyCooldown')">
                  <ATag v-if="(detail.key_cooldown_remaining ?? 0) > 0" color="orangered" size="small">
                    {{ $t('channel.detail.cooldownRemaining', { time: formatCooldown(detail.key_cooldown_remaining) }) }}
                  </ATag>
                  <ATag v-else color="green" size="small">{{ $t('channel.list.breakerNormal') }}</ATag>
                </ADescriptionsItem>
                <ADescriptionsItem v-if="detail.token_expires_at" :label="$t('channel.detail.tokenExpiresAt')">
                  {{ detail.token_expires_at }}
                </ADescriptionsItem>
              </ADescriptions>
              <AAlert
                v-if="(detail.key_cooldown_remaining ?? 0) > 0"
                type="warning"
                style="margin-top: 12px;"
              >
                {{ $t('channel.detail.cooldownAlert') }}
              </AAlert>
              <div style="margin-top: 12px;">
                <AButton type="outline" size="small" @click="showUpdateKeyModal = true">{{ $t('channel.keyUpdate.button') }}</AButton>
              </div>
            </ACard>

          </ATabPane>

          <!-- Tab 2: Model Abilities -->
          <ATabPane key="abilities" :title="$t('channel.ability.tabTitle')">
            <ACard :bordered="false">
              <template #title>
                <div class="flex items-center justify-between">
                  <span>{{ $t('channel.ability.configTitle') }}</span>
                  <div class="flex items-center gap-3">
                    <span v-if="abilitySavePending || hasUnsavedAbilities" style="color: #ff7d00; font-size: 13px">
                      {{ abilitySaving ? $t('channel.ability.unsavedSaving') : $t('channel.ability.unsaved') }}
                    </span>
                    <AButton
                      v-if="abilitySavePending || hasUnsavedAbilities"
                      type="primary"
                      status="warning"
                      size="small"
                      :loading="abilitySaving"
                      @click="handleManualSaveAbilities"
                    >{{ $t('channel.ability.saveChanges') }}</AButton>
                    <AButton type="primary" :disabled="abilitySaving" @click="openAddAbilityModal">{{ $t('channel.ability.add') }}</AButton>
                  </div>
                </div>
              </template>
              <div class="flex items-center justify-between mb-4">
                <span style="color: var(--color-text-3)">
                  {{ $t('channel.ability.configuredCount', { count: abilitiesData.length }) }}<template v-if="upstreamReuseCount">{{ $t('channel.ability.reusedSuffix', { count: upstreamReuseCount }) }}</template>
                </span>
              </div>
              <ATable
                :columns="abilityColumns"
                :data="abilitiesData"
                :loading="abilitiesLoading"
                :bordered="false"
                :stripe="true"
                :pagination="false"
                row-key="id"
              />
              <!-- 字段功能说明（面向运营者） -->
              <div class="mt-3 text-xs" style="color: var(--color-text-3); line-height: 1.7;">
                <div class="mb-1"><strong>{{ $t('channel.ability.fieldNotes') }}</strong></div>
                <div class="flex flex-wrap gap-x-6 gap-y-1">
                  <div>
                    <span style="font-weight: 500;">{{ $t('channel.ability.noteCapLabel') }}</span>{{ $t('channel.ability.noteCap') }}
                  </div>
                  <div>
                    <span style="font-weight: 500;">{{ $t('channel.ability.noteUpstreamLabel') }}</span>{{ $t('channel.ability.noteUpstream') }}
                  </div>
                  <div>
                    <span style="font-weight: 500;">{{ $t('channel.ability.noteCostLabel') }}</span>{{ $t('channel.ability.noteCost') }}
                  </div>
                  <div>
                    <span style="font-weight: 500;">{{ $t('channel.ability.noteEnabledLabel') }}</span>{{ $t('channel.ability.noteEnabled') }}
                  </div>
                </div>
              </div>
            </ACard>
          </ATabPane>

          <!-- Tab 3: Health Trend -->
          <ATabPane key="health_trend" :title="$t('channel.trend.tabTitle')">
            <ACard :bordered="false" style="padding-bottom: 16px;">
              <div style="display: flex; justify-content: flex-end; margin-bottom: 12px;">
                <RadioGroup type="button" :model-value="trendHours" @change="handleTrendHoursChange">
                  <Radio :value="1">1h</Radio>
                  <Radio :value="6">6h</Radio>
                  <Radio :value="24">24h</Radio>
                  <Radio :value="72">72h</Radio>
                </RadioGroup>
              </div>
              <ASpin :loading="trendLoading" style="width: 100%;">
                <div id="health-trend-chart" style="width: 100%; height: 400px;"></div>
              </ASpin>
            </ACard>
          </ATabPane>

          <!-- Tab 4: Debug Logs -->
          <ATabPane key="debug_logs" :title="$t('channel.debug.tabTitle')">
            <!-- 配置区块 -->
            <ACard :bordered="false" class="mb-4">
              <template #title>
                <div class="flex items-center" style="gap: 8px;">
                  <span>{{ $t('channel.debug.configTitle') }}</span>
                  <span style="font-size: 12px; color: var(--color-text-3); font-weight: normal;">{{ $t('channel.debug.configHint') }}</span>
                </div>
              </template>
              <template #extra>
                <div class="flex items-center" style="gap: 8px;">
                  <span style="font-size: 13px; color: var(--color-text-2);">{{ $t('channel.debug.switchLabel') }}</span>
                  <Switch
                    :model-value="!!detail.debug_log_enabled"
                    :loading="debugSwitchLoading"
                    @change="toggleDebugLog"
                  />
                </div>
              </template>

              <!-- 捕捉范围配置 -->
              <div class="form-group-title">{{ $t('channel.debug.captureTitle') }}</div>
              <div style="padding: 12px; background: var(--color-fill-1); border-radius: 6px;">
                <div class="flex items-center flex-wrap" style="gap: 10px 12px;">
                  <div style="display: flex; align-items: center; gap: 8px;">
                    <span style="font-size: 13px; color: var(--color-text-2); min-width: 60px;">{{ $t('channel.debug.tenantLabel') }}</span>
                    <ASelect
                      :model-value="debugTarget.tenantId"
                      :options="debugTenantOptions"
                      :placeholder="$t('channel.debug.tenantPlaceholder')"
                      allow-search
                      allow-clear
                      size="small"
                      style="width: 240px"
                      @search="searchDebugTenants"
                      @change="handleDebugTenantChange"
                    />
                  </div>
                  <div style="display: flex; align-items: center; gap: 8px;">
                    <span style="font-size: 13px; color: var(--color-text-2); min-width: 60px;">{{ $t('channel.debug.memberLabel') }}</span>
                    <ASelect
                      :model-value="debugTarget.userId"
                      :options="debugUserOptions"
                      :placeholder="$t('channel.debug.anyPlaceholder')"
                      allow-search
                      allow-clear
                      size="small"
                      style="width: 220px"
                      :disabled="!debugTarget.tenantId"
                      @change="handleDebugUserChange"
                    />
                  </div>
                  <div style="display: flex; align-items: center; gap: 8px;">
                    <span style="font-size: 13px; color: var(--color-text-2); min-width: 60px;">{{ $t('channel.debug.keyLabel') }}</span>
                    <ASelect
                      :model-value="debugTarget.apiKeyId"
                      :options="debugKeyOptions"
                      :placeholder="$t('channel.debug.anyPlaceholder')"
                      allow-search
                      allow-clear
                      size="small"
                      style="width: 260px"
                      :disabled="!debugTarget.tenantId"
                      @change="(v: any) => debugTarget.apiKeyId = v ?? null"
                    />
                  </div>
                  <AButton
                    size="small"
                    type="primary"
                    :loading="debugTargetSaving"
                    @click="saveDebugTarget"
                  >
                    <template #icon><icon-save /></template>
                    {{ $t('channel.debug.saveConfig') }}
                  </AButton>
                </div>
                <div style="margin-top: 8px; font-size: 12px; color: var(--color-text-3); padding-left: 2px;">
                  {{ $t('channel.debug.captureHint') }}
                </div>
              </div>
            </ACard>

            <!-- 日志列表区块 -->
            <ACard :bordered="false">
              <template #title>
                <div class="flex items-center justify-between" style="width: 100%;">
                  <div class="flex items-center" style="gap: 8px;">
                    <span>{{ $t('channel.debug.logTitle') }}</span>
                    <span v-if="debugStats && debugStats.total > 0" style="font-size: 12px; color: var(--color-text-3); font-weight: normal;">
                      {{ debugStats.oldest_at ? $t('channel.debug.statsSummaryOldest', { total: debugStats.total, size: formatBytes(debugStats.total_bytes || 0), oldest: debugStats.oldest_at }) : $t('channel.debug.statsSummary', { total: debugStats.total, size: formatBytes(debugStats.total_bytes || 0) }) }}
                    </span>
                  </div>
                  <Popconfirm :content="$t('channel.debug.confirmClear')" @ok="clearDebugLogs">
                    <AButton status="danger" type="outline" size="small" :disabled="!debugStats || debugStats.total === 0">
                      <template #icon><icon-delete /></template>
                      {{ $t('channel.debug.clearLogs') }}
                    </AButton>
                  </Popconfirm>
                </div>
              </template>

              <!-- 查询过滤 -->
              <div class="filter-bar mb-3">
                <Input v-model="debugFilter.request_id" placeholder="Request ID" size="small" style="width: 200px" allow-clear @clear="handleDebugFilter" @press-enter="handleDebugFilter" />
                <Input v-model="debugFilter.model_name" :placeholder="$t('monitor.col.model')" size="small" style="width: 160px" allow-clear @clear="handleDebugFilter" @press-enter="handleDebugFilter" />
                <ResponsiveRangePicker
                  v-model="debugFilter.dateRange"
                  size="small"
                  style="width: 240px"
                  format="YYYY-MM-DD"
                />
                <ASelect v-model="debugFilter.only_error" :options="[{ label: $t('channel.debug.allRecords'), value: false }, { label: $t('channel.debug.onlyErrors'), value: true }]" size="small" style="width: 110px" @change="handleDebugFilter" />
                <div class="filter-actions">
                  <AButton type="primary" size="small" @click="handleDebugFilter"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
                  <AButton size="small" @click="resetDebugFilter">{{ $t('layout.filter.reset') }}</AButton>
                </div>
              </div>

              <!-- 日志表格 -->
              <ATable
                :columns="debugColumns"
                :data="debugLogs"
                :loading="debugLoading"
                :bordered="false"
                :scroll-x="1380"
                size="small"
                row-key="id"
                :pagination="{
                  total: debugTotal,
                  current: debugPage,
                  pageSize: debugPageSize,
                  showTotal: true,
                }"
                @page-change="handleDebugPageChange"
              />
            </ACard>
          </ATabPane>
        </ATabs>
      </template>
    </ASpin>

    <!-- Edit Channel Modal -->
    <AModal v-model:visible="showEditModal" :title="$t('channel.edit.title')" :width="920" :mask-closable="false" :on-before-ok="handleEditSubmit" :ok-loading="editLoading">
      <AForm :model="editForm" :rules="editFormRules" :auto-label-width="true" layout="vertical">
        <!-- 供应商分类胶囊：过滤下方类型下拉（与创建渠道表单一致） -->
        <div class="provider-capsules">
          <span class="provider-capsules__label">{{ $t('channel.create.category') }}</span>
          <ARadioGroup v-model="editProviderCategory" type="button" size="small">
            <Radio v-for="(cat, key) in providerCategoryMap" :key="key" :value="key">{{ cat.label }}</Radio>
          </ARadioGroup>
        </div>
        <!-- 基础信息 -->
        <div class="form-group-title">{{ $t('channel.edit.groupBasic') }}</div>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.providerType')" required>
              <!-- 上游协议内联在类型后面（OpenAI/Codex 才出现），语义说明收进 Tooltip 免占行 -->
              <div style="display:flex;gap:8px;width:100%">
                <ASelect
                  v-model="editForm.type"
                  :options="editTypeOptions"
                  :placeholder="$t('channel.edit.searchProvider')"
                  allow-search
                  :filter-option="filterProviderOption"
                  style="flex:1"
                />
                <ATooltip v-if="protocolConfigurableTypes.includes(editForm.type)" :content="upstreamProtocolHelp(editForm.type)" position="top">
                  <ASelect
                    v-model="editForm.upstream_protocol"
                    :options="upstreamProtocolOptions"
                    :disabled="editForm.type === 35"
                    style="width: 128px; flex-shrink: 0"
                  />
                </ATooltip>
              </div>
            </AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.name')"><AInput v-model="editForm.name" /></AFormItem>
          </ACol>
        </ARow>
        <AFormItem v-if="editForm.type === 43" field="plugin_key" :label="$t('channel.create.bindPlugin')" required>
          <ASelect
            v-model="editForm.plugin_key"
            :options="pluginOptions"
            :placeholder="$t('channel.create.pluginPlaceholder')"
            allow-search
          />
          <template #extra>
            <span class="field-help">ⓘ {{ $t('channel.create.pluginRouteHint', { key: editForm.plugin_key || '{plugin_key}' }) }}</span>
          </template>
        </AFormItem>
        <AFormItem label="Base URL">
          <div style="display:flex;gap:8px;width:100%">
            <ASelect
              v-if="editForm.type !== 43"
              v-model="editForm.base_url_type"
              :options="baseURLTypeOptions"
              style="width: 130px; flex-shrink: 0"
            />
            <AInput v-model="editForm.base_url" :placeholder="$t('channel.edit.baseUrlPlaceholder')" style="flex:1" />
          </div>
          <template #extra>
            <span class="field-help">{{ $t('channel.edit.baseUrlHint') }}</span>
            <span v-if="endpointOverrideTypes.includes(editForm.type)" class="field-help" style="display:block">
              {{ $t('channel.create.endpointHint') }}
            </span>
          </template>
        </AFormItem>
        <!-- 端点覆盖：仅白名单类型渲染；默认折叠为一行摘要，展开后才显示三个路径输入框 -->
        <div v-if="endpointOverrideTypes.includes(editForm.type)" class="endpoint-override">
          <button
            type="button"
            class="endpoint-override__header"
            :aria-expanded="editEndpointExpanded"
            @click="editEndpointExpanded = !editEndpointExpanded"
          >
            <span class="endpoint-override__title">{{ $t('channel.create.endpointOverride') }}<span class="endpoint-override__tag">{{ $t('channel.create.optional') }}</span></span>
            <span class="endpoint-override__summary">
              {{ editOverriddenEndpointCount ? $t('channel.create.overriddenCount', { count: editOverriddenEndpointCount }) : $t('channel.create.useDefaultPath') }}
            </span>
            <span class="endpoint-override__toggle">
              {{ editEndpointExpanded ? $t('layout.filter.collapse') : $t('channel.create.configure') }}
              <IconDown class="endpoint-override__arrow" :class="{ 'is-open': editEndpointExpanded }" />
            </span>
          </button>
          <div v-show="editEndpointExpanded" class="endpoint-override__body">
            <div v-for="f in endpointOverrideFields" :key="f.key" class="endpoint-override__row">
              <span class="endpoint-override__label">{{ f.label }}</span>
              <AInput v-model="editForm.endpoint_overrides[f.key]" :placeholder="f.placeholder" allow-clear style="flex: 1" />
            </div>
            <div class="endpoint-override__help">ⓘ {{ endpointOverrideHelp }}</div>
          </div>
        </div>

        <!-- 调度与容量 -->
        <div class="form-group-title">{{ $t('channel.create.groupDispatch') }}</div>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.tier')">
              <ASelect v-model="editForm.tier" :options="tierOptions" />
              <template #extra><span class="field-help">{{ $t('channel.edit.tierHelp') }}</span></template>
            </AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.weight')">
              <AInputNumber v-model="editForm.weight" :min="0" :max="100" class="w-full" />
              <template #extra><span class="field-help">{{ $t('channel.create.weightHelp') }}</span></template>
            </AFormItem>
          </ACol>
        </ARow>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.maxConcurrency')">
              <AInputNumber v-model="editForm.max_concurrency" :min="0" class="w-full" />
              <template #extra><span class="field-help">{{ $t('channel.edit.maxConcurrencyHelp') }}</span></template>
            </AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.strictCapacity')">
              <ASwitch v-model="editForm.strict_capacity" />
              <template #extra><span class="field-help">{{ $t('channel.edit.strictCapacityHelp') }}</span></template>
            </AFormItem>
          </ACol>
        </ARow>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem :label="$t('channel.status.label')">
              <ASelect v-model="editForm.status" :options="[{ label: $t('monitor.state.enabled'), value: 'active' }, { label: $t('monitor.state.disabled'), value: 'disabled' }, { label: $t('channel.status.testing'), value: 'testing' }]" />
            </AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.testModel')"><AInput v-model="editForm.test_model" /></AFormItem>
          </ACol>
        </ARow>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem :label="$t('channel.create.useProxy')">
              <ASwitch v-model="editForm.use_proxy" />
            </AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem label="web_search → googleSearch" :tooltip="$t('channel.edit.searchMappingTip')">
              <ASwitch v-model="editForm.web_search_to_google_search" />
            </AFormItem>
          </ACol>
        </ARow>

        <AFormItem :label="$t('channel.create.remark')"><AInput v-model="editForm.remark" type="textarea" :auto-size="{ minRows: 2, maxRows: 4 }" /></AFormItem>
      </AForm>
    </AModal>

    <!-- Update Key Modal -->
    <AModal v-model:visible="showUpdateKeyModal" :title="$t('channel.keyUpdate.title')" :width="450" :on-before-ok="handleUpdateKey" :ok-loading="updateKeyLoading">
      <AForm :model="{ key: newApiKey }" layout="vertical">
        <AFormItem :label="$t('channel.keyUpdate.newKeyLabel')" required>
          <AInput v-model="newApiKey" type="textarea" :auto-size="{ minRows: 3, maxRows: 5 }" :placeholder="$t('channel.keyUpdate.newKeyPlaceholder')" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Clone Channel Modal -->
    <AModal v-model:visible="showCloneModal" :title="$t('channel.detail.clone')" :width="500" :on-before-ok="handleClone" :ok-loading="cloneLoading">
      <AForm :model="cloneForm" layout="vertical">
        <AFormItem :label="$t('channel.clone.nameLabel')">
          <AInput v-model="cloneForm.name" :placeholder="$t('channel.clone.namePlaceholder', { name: detail?.name || '' })" />
        </AFormItem>
        <AFormItem label="API Key" required>
          <AInput v-model="cloneForm.api_key" type="textarea" :auto-size="{ minRows: 3, maxRows: 5 }" :placeholder="$t('channel.clone.keyPlaceholder')" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Add Ability Modal：清单以「平台模型名」为主语，上游模型名可选且可多处共用 -->
    <AModal
      v-model:visible="showAddAbilityModal"
      :title="$t('channel.addAbility.title')"
      :width="900"
      :mask-closable="false"
      :on-before-ok="handleAddAbility"
      :ok-text="addableCount ? $t('channel.addAbility.okAdd', { count: addableCount }) : $t('common.action.confirm')"
      unmount-on-close
    >
      <div class="add-ability-body">
        <!-- ① 录入：手输/粘贴的平台模型名，或从上游列表点选上游模型 -->
        <div class="model-picker-row">
          <div class="tag-field" :class="{ 'is-focus': tagFieldFocused }" @click="focusTagInput">
            <input
              ref="tagInputRef"
              v-model="tagInputText"
              class="tag-field-input"
              :aria-label="$t('channel.ability.colPlatformModel')"
              :placeholder="$t('channel.addAbility.inputPlaceholder')"
              @keydown="handleTagInputKeydown"
              @paste="handleTagPaste"
              @focus="tagFieldFocused = true"
              @blur="handleTagInputBlur"
            />
          </div>
          <AButton class="fetch-upstream-btn" :loading="upstreamLoading" @click="toggleUpstreamPanel">
            {{ upstreamPanelOpen ? $t('channel.addAbility.collapseUpstream') : $t('channel.addAbility.fetchUpstream') }}
          </AButton>
        </div>

        <!-- JS 插件渠道：绑定插件的支持清单提示——上游模型名必须落在清单内，否则启用后调用 400 -->
        <I18nT v-if="isJSPluginChannel && pluginModelsLoaded" keypath="channel.addAbility.pluginHint" tag="div" class="plugin-models-hint" scope="global">
          <template #plugin><b>{{ detail?.plugin_key }}</b></template>
          <template #models>{{ pluginSupportedSummary }}</template>
        </I18nT>

        <div v-if="upstreamPanelOpen" class="upstream-panel">
          <div class="upstream-toolbar">
            <AInput v-model="upstreamKeyword" size="small" :placeholder="$t('channel.addAbility.searchUpstream')" allow-clear style="width: 220px" />
            <AButton size="small" :loading="upstreamLoading" @click="loadUpstreamModels()">{{ $t('channel.addAbility.refresh') }}</AButton>
            <span v-if="upstreamFetched && !upstreamError" class="upstream-meta">
              {{ $t('channel.addAbility.upstreamMeta', { count: upstreamModels.length }) }}
            </span>
          </div>

          <div v-if="upstreamError" class="upstream-error">{{ upstreamError }}</div>

          <ASpin :loading="upstreamLoading" style="width: 100%; display: block">
            <div v-if="filteredUpstreamModels.length" class="upstream-list">
              <div
                v-for="m in filteredUpstreamModels"
                :key="m.id"
                class="upstream-item"
                :class="{ 'is-existing': upstreamMatchedBy(m.id), 'is-pending': isUpstreamPending(m.id) }"
                :title="upstreamMatchedBy(m.id) ? $t('channel.addAbility.upstreamExistingTip') : $t('channel.addAbility.upstreamClickTip')"
                @click="toggleUpstreamModel(m.id)"
              >
                <span class="upstream-item-check" :class="{ 'is-on': isUpstreamPending(m.id) }">{{ upstreamPendingCount(m.id) || '+' }}</span>
                <span class="upstream-item-name">{{ m.id }}</span>
                <span v-if="isUpstreamPending(m.id)" class="upstream-item-tag is-on">{{ $t('channel.addAbility.pendingTag', { count: upstreamPendingCount(m.id) }) }}</span>
                <span v-else-if="upstreamMatchedBy(m.id)" class="upstream-item-tag">{{ $t('channel.addAbility.configuredTag') }}</span>
                <span v-else-if="isUncataloged(m.id)" class="upstream-item-tag is-warn">{{ $t('channel.addAbility.uncatalogedTag') }}</span>
                <span v-else-if="isDeprecatedModel(m.id)" class="upstream-item-tag is-warn">{{ $t('channel.addAbility.deprecatedTag') }}</span>
              </div>
            </div>
            <AEmpty v-else-if="upstreamFetched && !upstreamError" :description="$t('channel.addAbility.noUpstreamMatch')" />
            <div v-else-if="!upstreamError" class="upstream-empty">{{ $t('channel.addAbility.fetchingUpstream') }}</div>
          </ASpin>
        </div>

        <!-- ② 待添加清单：一行 = 一条能力。平台模型名是唯一键；上游模型名留空 = 同名，可多处重复 -->
        <div class="pending-section">
          <div class="pending-header">
            <I18nT keypath="channel.addAbility.pendingTitle" tag="span" class="pending-title" scope="global">
              <template #count><b>{{ pendingRows.length }}</b></template>
            </I18nT>
            <span class="pending-sub">{{ $t('channel.addAbility.pendingSub') }}</span>
            <span class="upstream-toolbar-gap"></span>
            <AButton v-if="suggestableRows.length" type="text" size="mini" @click="applyAllSuggestions">
              {{ $t('channel.addAbility.applySuggestions', { count: suggestableRows.length }) }}
            </AButton>
            <AButton v-if="pendingRows.length" type="text" size="mini" status="danger" @click="clearPendingModels">{{ $t('layout.filter.clear') }}</AButton>
          </div>

          <div v-if="pendingRows.length" class="pending-list">
            <div class="pending-row pending-row-head">
              <span>{{ $t('channel.ability.colPlatformModel') }}</span>
              <span></span>
              <span>{{ $t('channel.ability.colUpstreamModel') }}</span>
              <span>{{ $t('monitor.col.status') }}</span>
              <span class="pending-actions-head">{{ $t('monitor.col.actions') }}</span>
            </div>
            <div v-for="r in pendingRows" :key="r.key" class="pending-row" :class="{ 'is-skip': r.status === 'exists' }">
              <AAutoComplete
                :ref="(el: any) => bindPlatformInput(r.key, el)"
                :model-value="r.platform"
                :data="platformModelOptions"
                size="small"
                allow-clear
                :status="!r.platform ? 'error' : undefined"
                :placeholder="r.upstream || $t('channel.addAbility.platformRequiredPlaceholder')"
                :aria-label="$t('channel.addAbility.platformAria', { upstream: r.upstream || $t('channel.addAbility.sameName') })"
                @update:model-value="(v: string) => setRowPlatform(r.key, v)"
              />
              <span class="pending-arrow" :class="{ 'is-mapped': r.mapped }" aria-hidden="true">→</span>
              <AInput
                :model-value="r.upstream"
                size="small"
                allow-clear
                :placeholder="r.platform || $t('channel.ability.sameNamePlaceholder')"
                :aria-label="$t('channel.addAbility.upstreamAria', { row: r.platform || $t('channel.addAbility.thisRow') })"
                @update:model-value="(v: string) => setRowUpstream(r.key, v)"
              />
              <span class="pending-status">
                <ATag
                  v-if="r.pluginUnsupported"
                  size="small"
                  color="orange"
                  :title="$t('channel.addAbility.pluginRejectTip', { upstream: r.upstream || r.platform })"
                >{{ $t('channel.ability.pluginUnsupported') }}</ATag>
                <ATag v-if="!r.platform" size="small" color="red">{{ $t('channel.addAbility.platformBlank') }}</ATag>
                <ATag v-else-if="r.status === 'exists'" size="small" color="gray">{{ $t('channel.addAbility.existsTag') }}</ATag>
                <ATag v-else-if="r.status === 'dup'" size="small" color="red">{{ $t('channel.addAbility.dupTag') }}</ATag>
                <template v-else-if="r.status === 'uncataloged'">
                  <AButton
                    v-if="r.suggestion"
                    type="text"
                    size="mini"
                    class="pending-suggest"
                    :title="$t('channel.addAbility.suggestionTip', { platform: r.platform, suggestion: r.suggestion })"
                    @click="setRowPlatform(r.key, r.suggestion)"
                  >{{ $t('channel.addAbility.suggestBtn') }} → {{ r.suggestion }}</AButton>
                  <ATag v-else size="small" color="orange" :title="$t('channel.addAbility.uncatalogedTip')">{{ $t('channel.addAbility.uncatalogedTag') }}</ATag>
                </template>
                <ATag
                  v-else-if="r.status === 'deprecated'"
                  size="small"
                  color="orange"
                  :title="$t('channel.addAbility.deprecatedTip', { platform: r.platform })"
                >{{ $t('channel.addAbility.deprecatedTag') }}</ATag>
                <ATag v-else-if="r.mapped" size="small" color="arcoblue">{{ $t('channel.addAbility.mappedTag') }}</ATag>
              </span>
              <span class="pending-actions">
                <AButton
                  type="text"
                  size="mini"
                  :aria-label="$t('channel.addAbility.duplicateAria', { upstream: r.upstream || r.platform })"
                  :title="$t('channel.addAbility.duplicateTip')"
                  @click="duplicatePendingRow(r)"
                >{{ $t('channel.addAbility.duplicateBtn') }}</AButton>
                <AButton type="text" size="mini" :aria-label="$t('channel.addAbility.removeRowAria', { key: r.key })" @click="removePendingRow(r.key)">{{ $t('channel.ability.remove') }}</AButton>
              </span>
            </div>
          </div>
          <div v-else class="pending-empty">{{ $t('channel.addAbility.pendingEmpty') }}</div>
        </div>
      </div>
    </AModal>

    <!-- 规格能力声明配置弹窗：留空/不勾选 = 该维度不限制；全部留空 = 兼容存量默认放行。
         调度器按请求规格对候选渠道做硬过滤，声明写错会让请求被错误排除（400），后端保存时同口径校验 -->
    <AModal
      v-model:visible="showCapabilityModal"
      :width="'min(900px, calc(100vw - 32px))'"
      :mask-closable="false"
      :on-before-ok="handleCapabilitySubmit"
      unmount-on-close
    >
      <template #title>
        <div class="cap-title">
          <span class="cap-title-main">{{ $t('channel.cap.popTitle') }}</span>
          <span class="cap-title-cat">{{ capabilityIsImage ? $t('channel.capCfg.catImage') : $t('channel.capCfg.catVideo') }}</span>
          <span v-if="capabilityTarget?.model_name" class="cap-title-model" :title="capabilityTarget.model_name">{{ capabilityTarget.model_name }}</span>
        </div>
      </template>
      <div class="cap-body">
        <!-- 配置方式切换：自制分段控件（Arco RadioGroup 走蓝色 token，与品牌青绿不一致） -->
        <div class="cap-topbar">
          <div class="cap-seg" role="tablist" :aria-label="$t('channel.capCfg.modeAria')">
            <button
              type="button"
              role="tab"
              class="cap-seg-btn"
              :class="{ 'is-active': capabilityMode === 'form' }"
              :aria-selected="capabilityMode === 'form'"
              @click="switchCapabilityMode('form')"
            >{{ $t('channel.capCfg.modeForm') }}</button>
            <button
              type="button"
              role="tab"
              class="cap-seg-btn"
              :class="{ 'is-active': capabilityMode === 'json' }"
              :aria-selected="capabilityMode === 'json'"
              @click="switchCapabilityMode('json')"
            >{{ $t('channel.capCfg.modeJson') }}</button>
          </div>
          <span class="cap-topbar-tip">{{ $t('channel.capCfg.topbarTip') }}</span>
        </div>

        <!-- JSON 高级模式：完整声明（含组合约束 profiles） -->
        <template v-if="capabilityMode === 'json'">
          <div class="cap-json-toolbar">
            <span class="cap-json-tip">{{ capabilityJsonTip }}</span>
            <AButton size="mini" :disabled="!capabilityJsonState.valid" @click="formatCapabilityJson">{{ $t('channel.capCfg.format') }}</AButton>
          </div>
          <ATextarea
            v-model="capabilityJsonText"
            :auto-size="{ minRows: 14, maxRows: 24 }"
            spellcheck="false"
            class="cap-json-editor"
            :class="{ 'is-invalid': !capabilityJsonState.valid }"
            :placeholder="capabilityJsonPlaceholder"
          />
          <div v-if="!capabilityJsonState.valid" class="cap-error">{{ capabilityJsonState.error }}</div>
          <div v-else class="cap-json-ok">{{ capabilityJsonText.trim() ? $t('channel.capCfg.jsonOk') : $t('channel.capCfg.emptyUnlimited') }}</div>
        </template>

        <!-- 表单模式：按维度分卡，控件统一为 pill / 分段 / 紧凑输入 -->
        <template v-else>
          <div v-if="capabilityHasProfiles" class="cap-notice is-warn">
            {{ $t('channel.capCfg.profilesNotice', { count: capabilityProfiles.length }) }}
          </div>

          <!-- 图片模型专属布局：画面规格整宽双列字段 + 下排「输出约束 / 图生图」双卡对齐，消除右半大片留白 -->
          <div v-if="capabilityIsImage" class="cap-image-layout">
            <section class="cap-card">
              <div class="cap-card-head">
                <span class="cap-card-title">{{ $t('channel.capCfg.cardVisual') }}</span>
                <span class="cap-card-desc">{{ $t('channel.capCfg.visualDesc') }}</span>
              </div>
              <div class="cap-image-fields">
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.cap.labelResolutions') }}</div>
                  <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelResolutions')">
                    <button
                      v-for="o in imageResolutionOptions"
                      :key="o.value"
                      type="button"
                      class="cap-chip"
                      :class="{ 'is-on': imageCapForm.resolutions.includes(o.value) }"
                      :aria-pressed="imageCapForm.resolutions.includes(o.value)"
                      @click="toggleCapValue(imageCapForm.resolutions, o.value)"
                    >{{ o.label }}</button>
                  </div>
                  <AInput v-model="imageCapForm.extraResolutions" size="small" allow-clear :placeholder="$t('channel.capCfg.extraResolutionsPlaceholder')">
                    <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
                  </AInput>
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.cap.labelRatios') }}</div>
                  <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelRatios')">
                    <button
                      v-for="o in imageRatioOptions"
                      :key="o.value"
                      type="button"
                      class="cap-chip"
                      :class="{ 'is-on': imageCapForm.aspectRatios.includes(o.value) }"
                      :aria-pressed="imageCapForm.aspectRatios.includes(o.value)"
                      @click="toggleCapValue(imageCapForm.aspectRatios, o.value)"
                    >{{ o.label }}</button>
                  </div>
                  <AInput v-model="imageCapForm.extraAspectRatios" size="small" allow-clear :placeholder="$t('channel.capCfg.extraRatiosPlaceholder')">
                    <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
                  </AInput>
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.cap.labelQualities') }}</div>
                  <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelQualities')">
                    <button
                      v-for="o in imageQualityOptions"
                      :key="o.value"
                      type="button"
                      class="cap-chip"
                      :class="{ 'is-on': imageCapForm.qualities.includes(o.value) }"
                      :aria-pressed="imageCapForm.qualities.includes(o.value)"
                      @click="toggleCapValue(imageCapForm.qualities, o.value)"
                    >{{ o.label }}</button>
                  </div>
                  <AInput v-model="imageCapForm.extraQualities" size="small" allow-clear :placeholder="$t('channel.capCfg.extraQualitiesPlaceholder')">
                    <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
                  </AInput>
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.cap.labelFormats') }} <span class="cap-field-hint">{{ $t('channel.capCfg.jpgHint') }}</span></div>
                  <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelFormats')">
                    <button
                      v-for="o in formatOptions"
                      :key="o.value"
                      type="button"
                      class="cap-chip"
                      :class="{ 'is-on': imageCapForm.formats.includes(o.value) }"
                      :aria-pressed="imageCapForm.formats.includes(o.value)"
                      @click="toggleCapValue(imageCapForm.formats, o.value)"
                    >{{ o.label }}</button>
                  </div>
                  <AInput v-model="imageCapForm.extraFormats" size="small" allow-clear :placeholder="$t('channel.capCfg.extraFormatsPlaceholder')">
                    <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
                  </AInput>
                  <div class="cap-field-note">{{ $t('channel.capCfg.formatsNote') }}</div>
                </div>
              </div>
            </section>

            <div class="cap-image-bottom">
              <!-- 输出约束 -->
              <section class="cap-card">
                <div class="cap-card-head">
                  <span class="cap-card-title">{{ $t('channel.capCfg.cardOutput') }}</span>
                  <span class="cap-card-desc">{{ $t('channel.capCfg.emptyUnlimitedShort') }}</span>
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.cap.labelTransparent') }}</div>
                  <div class="cap-seg cap-seg-block" role="group" :aria-label="$t('channel.cap.labelTransparent')">
                    <button
                      v-for="o in triOptions"
                      :key="o.value"
                      type="button"
                      class="cap-seg-btn"
                      :class="{ 'is-active': imageCapForm.transparent === o.value }"
                      :aria-pressed="imageCapForm.transparent === o.value"
                      @click="imageCapForm.transparent = o.value"
                    >{{ o.label }}</button>
                  </div>
                  <div class="cap-field-note">{{ $t('channel.capCfg.transparentNote') }}</div>
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.capCfg.maxCountLabel') }} <span class="cap-field-hint">{{ $t('channel.capCfg.unitImage') }}</span></div>
                  <AInputNumber v-model="imageCapForm.maxCount" :min="1" :max="10" :precision="0" :placeholder="$t('channel.capCfg.unlimitedPlaceholder')" :aria-label="$t('channel.capCfg.maxCountLabel')" />
                  <div class="cap-field-note">{{ $t('channel.capCfg.maxCountNote') }}</div>
                </div>
              </section>

              <!-- 图生图（图片专属：精简自视频「参考素材」，仅保留对图片有意义的开关与参考图上限） -->
              <section class="cap-card">
                <div class="cap-card-head">
                  <span class="cap-card-title">{{ $t('channel.capCfg.cardImg2img') }}</span>
                  <span class="cap-card-desc">{{ $t('channel.capCfg.emptyUnlimitedShort') }}</span>
                </div>
                <div class="cap-ref-switch">
                  <ASwitch v-model="imageCapForm.textOnly" :aria-label="$t('channel.capCfg.textOnlyImageAria')" />
                  <div class="cap-ref-switch-text">
                    <div class="cap-ref-switch-title">{{ imageCapForm.textOnly ? $t('channel.capCfg.textOnlyImage') : $t('channel.capCfg.img2imgOn') }}</div>
                    <div class="cap-ref-switch-desc">
                      {{ imageCapForm.textOnly ? $t('channel.capCfg.textOnlyImageDesc') : $t('channel.capCfg.img2imgDesc') }}
                    </div>
                  </div>
                </div>
                <div v-if="!imageCapForm.textOnly" class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.capCfg.refImagesLabel') }} <span class="cap-field-hint">{{ $t('channel.capCfg.unitImage') }}</span></div>
                  <AInputNumber v-model="imageCapForm.maxRefImages" :min="1" :max="99" :precision="0" :placeholder="$t('channel.capCfg.unlimitedPlaceholder')" :aria-label="$t('channel.capCfg.refImagesAria')" />
                  <div class="cap-field-note">{{ $t('channel.capCfg.refImagesNote') }}</div>
                </div>
              </section>
            </div>
          </div>

          <!-- 视频模型：两列布局：左「画面 + 时长音频」/ 右「参考素材」，整屏可见无需滚动 -->
          <div v-else class="cap-grid-main">
            <div class="cap-col">
          <!-- 画面规格 -->
          <section class="cap-card">
            <div class="cap-card-head">
              <span class="cap-card-title">{{ $t('channel.capCfg.cardVisual') }}</span>
              <span class="cap-card-desc">{{ $t('channel.capCfg.visualDesc') }}</span>
            </div>
            <div class="cap-field">
              <div class="cap-field-label">{{ $t('channel.cap.labelResolutions') }}</div>
              <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelResolutions')">
                <button
                  v-for="o in videoResolutionOptions"
                  :key="o.value"
                  type="button"
                  class="cap-chip"
                  :class="{ 'is-on': videoCapForm.resolutions.includes(o.value) }"
                  :aria-pressed="videoCapForm.resolutions.includes(o.value)"
                  @click="toggleCapValue(videoCapForm.resolutions, o.value)"
                >{{ o.label }}</button>
              </div>
              <AInput v-model="videoCapForm.extraResolutions" size="small" allow-clear :placeholder="$t('channel.capCfg.extraResolutionsVideoPlaceholder')">
                <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
              </AInput>
            </div>
            <div class="cap-field">
              <div class="cap-field-label">{{ $t('channel.cap.labelRatios') }}</div>
              <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelRatios')">
                <button
                  v-for="o in videoRatioOptions"
                  :key="o.value"
                  type="button"
                  class="cap-chip"
                  :class="{ 'is-on': videoCapForm.aspectRatios.includes(o.value) }"
                  :aria-pressed="videoCapForm.aspectRatios.includes(o.value)"
                  @click="toggleCapValue(videoCapForm.aspectRatios, o.value)"
                >{{ o.label }}</button>
              </div>
              <AInput v-model="videoCapForm.extraAspectRatios" size="small" allow-clear :placeholder="$t('channel.capCfg.extraRatiosPlaceholder')">
                <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
              </AInput>
            </div>
            <div class="cap-field">
              <div class="cap-field-label">{{ $t('channel.cap.labelQualities') }}</div>
              <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelQualities')">
                <button
                  v-for="o in videoQualityOptions"
                  :key="o.value"
                  type="button"
                  class="cap-chip"
                  :class="{ 'is-on': videoCapForm.qualities.includes(o.value) }"
                  :aria-pressed="videoCapForm.qualities.includes(o.value)"
                  @click="toggleCapValue(videoCapForm.qualities, o.value)"
                >{{ o.label }}</button>
              </div>
              <AInput v-model="videoCapForm.extraQualities" size="small" allow-clear :placeholder="$t('channel.capCfg.extraQualitiesPlaceholder')">
                <template #prefix><span class="cap-prefix">{{ $t('channel.capCfg.custom') }}</span></template>
              </AInput>
            </div>
          </section>

          <!-- 时长与音频（视频表单专属字段，图片布局不渲染） -->
          <section class="cap-card">
            <div class="cap-card-head">
              <span class="cap-card-title">{{ $t('channel.capCfg.cardDurationAudio') }}</span>
              <span class="cap-card-desc">{{ $t('channel.capCfg.emptyUnlimitedShort') }}</span>
            </div>
            <div class="cap-field">
              <div class="cap-field-label">{{ $t('channel.capCfg.durationLabel') }}</div>
              <div class="cap-duration-row">
                <AInputNumber
                  v-model="videoCapForm.minDuration"
                  :min="1"
                  :max="600"
                  :precision="0"
                  :placeholder="$t('channel.capCfg.durationMinPlaceholder')"
                  :status="capabilityDurationInvalid ? 'error' : undefined"
                  :aria-label="$t('channel.capCfg.durationMinAria')"
                />
                <span class="cap-duration-sep">{{ $t('channel.capCfg.durationTo') }}</span>
                <AInputNumber
                  v-model="videoCapForm.maxDuration"
                  :min="1"
                  :max="600"
                  :precision="0"
                  :placeholder="$t('channel.capCfg.durationMaxPlaceholder')"
                  :status="capabilityDurationInvalid ? 'error' : undefined"
                  :aria-label="$t('channel.capCfg.durationMaxAria')"
                />
                <span class="cap-duration-unit">{{ $t('channel.cap.secSuffix') }}</span>
              </div>
              <div v-if="capabilityDurationInvalid" class="cap-error">{{ $t('channel.capCfg.durationInvalidInline') }}</div>
            </div>
            <div class="cap-grid-2">
              <div class="cap-field">
                <div class="cap-field-label">{{ $t('layout.caps.smartDuration') }} <span class="cap-field-hint">duration = -1</span></div>
                <div class="cap-seg cap-seg-block" role="group" :aria-label="$t('layout.caps.smartDuration')">
                  <button
                    v-for="o in triOptions"
                    :key="o.value"
                    type="button"
                    class="cap-seg-btn"
                    :class="{ 'is-active': videoCapForm.smartDuration === o.value }"
                    :aria-pressed="videoCapForm.smartDuration === o.value"
                    @click="videoCapForm.smartDuration = o.value"
                  >{{ o.label }}</button>
                </div>
              </div>
              <div class="cap-field">
                <div class="cap-field-label">{{ $t('channel.cap.labelAudio') }}</div>
                <div class="cap-seg cap-seg-block" role="group" :aria-label="$t('channel.cap.labelAudio')">
                  <button
                    v-for="o in triOptions"
                    :key="o.value"
                    type="button"
                    class="cap-seg-btn"
                    :class="{ 'is-active': videoCapForm.audio === o.value }"
                    :aria-pressed="videoCapForm.audio === o.value"
                    @click="videoCapForm.audio = o.value"
                  >{{ o.label }}</button>
                </div>
              </div>
            </div>
          </section>

            </div>
            <div class="cap-col">
          <!-- 参考素材（视频专属） -->
          <section class="cap-card">
            <div class="cap-card-head">
              <span class="cap-card-title">{{ $t('channel.cap.labelReferences') }}</span>
              <span class="cap-card-desc">{{ $t('channel.capCfg.referencesDesc') }}</span>
            </div>
            <div class="cap-ref-switch">
              <ASwitch v-model="videoCapForm.textOnly" :aria-label="$t('channel.capCfg.textOnlyVideoAria')" />
              <div class="cap-ref-switch-text">
                <div class="cap-ref-switch-title">{{ videoCapForm.textOnly ? $t('channel.cap.textToVideoOnly') : $t('channel.capCfg.referencesAllowed') }}</div>
                <div class="cap-ref-switch-desc">
                  {{ videoCapForm.textOnly ? $t('channel.capCfg.textOnlyVideoDesc') : $t('channel.capCfg.referencesDesc2') }}
                </div>
              </div>
            </div>
            <template v-if="!videoCapForm.textOnly">
              <div class="cap-field">
                <div class="cap-field-label">{{ $t('channel.capCfg.supportedRoles') }}</div>
                <div class="cap-chips" role="group" :aria-label="$t('channel.cap.labelRefRoles')">
                  <button
                    v-for="o in refRoleOptions"
                    :key="o.value"
                    type="button"
                    class="cap-chip"
                    :class="{ 'is-on': videoCapForm.refRoles.includes(o.value) }"
                    :aria-pressed="videoCapForm.refRoles.includes(o.value)"
                    :title="o.value"
                    @click="toggleCapValue(videoCapForm.refRoles, o.value)"
                  >{{ o.label }}</button>
                </div>
                <div class="cap-field-note">{{ $t('channel.capCfg.rolesNote') }}</div>
              </div>
              <div class="cap-grid-3">
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.capCfg.refImagesLabel') }} <span class="cap-field-hint">{{ $t('channel.capCfg.unitImage') }}</span></div>
                  <AInputNumber v-model="videoCapForm.maxRefImages" :min="1" :max="99" :precision="0" :placeholder="$t('channel.capCfg.unlimitedPlaceholder')" :aria-label="$t('channel.capCfg.refImagesAria')" />
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.capCfg.refVideosLabel') }} <span class="cap-field-hint">{{ $t('channel.capCfg.unitClip') }}</span></div>
                  <AInputNumber v-model="videoCapForm.maxRefVideos" :min="1" :max="99" :precision="0" :placeholder="$t('channel.capCfg.unlimitedPlaceholder')" :aria-label="$t('channel.capCfg.refVideosAria')" />
                </div>
                <div class="cap-field">
                  <div class="cap-field-label">{{ $t('channel.capCfg.refAudiosLabel') }} <span class="cap-field-hint">{{ $t('channel.capCfg.unitClip') }}</span></div>
                  <AInputNumber v-model="videoCapForm.maxRefAudios" :min="1" :max="99" :precision="0" :placeholder="$t('channel.capCfg.unlimitedPlaceholder')" :aria-label="$t('channel.capCfg.refAudiosAria')" />
                </div>
              </div>
            </template>
          </section>
            </div>
          </div>
        </template>

        <!-- 实时摘要：按保存提交口径预览最终生效的声明，便于保存前复核 -->
        <div class="cap-summary" :class="{ 'is-empty': !capabilityLiveSummary }">
          <span class="cap-summary-label">{{ $t('channel.capCfg.currentDeclaration') }}</span>
          <span class="cap-summary-value">{{ capabilityLiveSummary || $t('channel.capCfg.emptyDeclaration') }}</span>
          <AButton v-if="capabilityHasInput" type="text" size="mini" class="cap-summary-clear" @click="resetCapabilityForm">{{ $t('layout.filter.clear') }}</AButton>
        </div>
      </div>
    </AModal>

    <!-- 模型能力行快捷测试弹窗（行「测试」按钮入口，打开即自动测试对应模型） -->
    <ChannelModelTestModal
      v-model:visible="showModelTestModal"
      :channel-id="channelId"
      :channel-name="detail?.name"
      :auto-test-model="autoTestModel"
    />

    <!-- Debug Log Detail Drawer -->
    <ADrawer v-model:visible="showDebugDetail" :title="$t('channel.debug.drawerTitle')" :width="880" unmount-on-close>
      <ASpin :loading="debugDetailLoading" style="width: 100%; display: block;">
        <template v-if="debugDetail">
          <ADescriptions :column="2" bordered size="small" class="mb-4">
            <ADescriptionsItem v-for="item in debugMetaItems" :key="item.label" :label="item.label" :span="item.span || 1">
              <div class="debug-meta-row">
                <span class="debug-meta-text" :class="{ mono: item.mono }" :style="item.color ? { color: item.color, fontWeight: 600 } : undefined">
                  {{ item.value || '-' }}
                </span>
                <Button v-if="item.value" size="mini" type="text" class="debug-copy-btn" @click="copyText(item.value, item.label)">{{ $t('channel.test.copy') }}</Button>
              </div>
            </ADescriptionsItem>
          </ADescriptions>

          <ACollapse :bordered="false" :default-active-key="['client_req']">
            <ACollapseItem v-for="seg in debugSegments" :key="seg.key" :header="`${seg.title}（${formatBytes(seg.bytes)}）`" :header-style="{ fontSize: '13px', fontWeight: 600 }">
              <div class="debug-seg-label">
                <span>{{ $t('channel.debug.headersLabel') }}</span>
                <Button v-if="seg.headers" size="mini" type="text" class="debug-copy-btn" @click="copyText(formatHeaders(seg.headers), $t('channel.debug.headersLabel'))">{{ $t('channel.test.copy') }}</Button>
              </div>
              <pre class="debug-pre">{{ seg.headers ? formatHeaders(seg.headers) : $t('channel.debug.noneText') }}</pre>

              <div class="debug-seg-label" style="margin-top: 10px;">
                <span>
                  {{ $t('channel.debug.contentLabel', { type: seg.contentType || $t('channel.debug.unknownType'), b64: seg.encoding === 'base64' ? $t('channel.debug.base64Label') : '' }) }}
                </span>
                <Button v-if="seg.body" size="mini" type="text" class="debug-copy-btn" @click="copySegBody(seg)">{{ $t('channel.test.copy') }}</Button>
              </div>
              <template v-if="seg.encoding === 'base64'">
                <div class="debug-binary-note">
                  {{ seg.imageUri ? $t('channel.debug.binaryPreview', { size: formatBytes(seg.bytes) }) : $t('channel.debug.binaryCopy', { size: formatBytes(seg.bytes) }) }}
                </div>
                <img v-if="seg.imageUri" :src="seg.imageUri" style="max-width: 100%; max-height: 320px; border-radius: 6px; margin-top: 8px; border: 1px solid var(--color-border-2);" alt="binary preview" />
              </template>
              <pre v-else class="debug-pre">{{ seg.bodyText || $t('channel.debug.noContentText') }}</pre>
            </ACollapseItem>
          </ACollapse>
        </template>
      </ASpin>
    </ADrawer>
  </div>
</template>

<style scoped>
.field-help { color: var(--color-text-3); font-size: 12px; }
.debug-seg-label {
  display: flex; align-items: center; justify-content: space-between; gap: 8px;
  font-size: 12px; font-weight: 600; color: var(--color-text-2); margin-bottom: 6px;
}
.debug-meta-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; }
.debug-meta-text { min-width: 0; word-break: break-all; }
.debug-meta-text.mono { font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace; font-size: 12px; }
.debug-copy-btn { flex-shrink: 0; color: var(--color-text-3); }
.debug-copy-btn:hover { color: rgb(var(--primary-6)); }
.debug-pre {
  font-size: 12px; line-height: 1.6; margin: 0; padding: 10px; border-radius: 6px;
  background: var(--color-fill-1); color: var(--color-text-2);
  white-space: pre-wrap; word-break: break-all; max-height: 360px; overflow-y: auto;
}
.debug-binary-note {
  font-size: 12px; color: var(--color-text-3); padding: 8px 10px; border-radius: 6px;
  background: var(--color-fill-1);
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
/* 供应商分类胶囊条：置于表单顶部，视觉上与表单分组标题对齐（与创建渠道弹窗一致） */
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
/* 端点覆盖：默认折叠为一行摘要条（与创建渠道弹窗同款），展开后显示三行路径输入 */
.endpoint-override {
  margin-bottom: 16px;
  border: 1px solid var(--ta-border-lighter, var(--color-border-2));
  border-radius: var(--ta-radius, 6px);
  background: var(--color-fill-1);
}
.endpoint-override__header {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 8px 12px;
  border: 0;
  background: transparent;
  cursor: pointer;
  font-family: inherit;
  font-size: 13px;
  color: var(--color-text-1);
  text-align: left;
}
.endpoint-override__title {
  font-weight: 500;
  flex-shrink: 0;
}
.endpoint-override__tag {
  margin-left: 4px;
  font-size: 11px;
  font-weight: 400;
  color: var(--color-text-3);
}
.endpoint-override__summary {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: var(--color-text-3);
}
.endpoint-override__toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  font-size: 12px;
  color: rgb(var(--primary-6));
}
.endpoint-override__arrow {
  font-size: 12px;
  transition: transform 0.2s;
}
.endpoint-override__arrow.is-open {
  transform: rotate(180deg);
}
.endpoint-override__body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px 10px;
  border-top: 1px solid var(--ta-border-lighter, var(--color-border-2));
}
.endpoint-override__row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.endpoint-override__label {
  width: 64px;
  flex-shrink: 0;
  font-size: 12px;
  color: var(--color-text-2);
}
.endpoint-override__help {
  font-size: 12px;
  line-height: 1.5;
  color: var(--color-text-3);
}

/* === 添加模型能力弹窗 === */
.add-ability-body { display: flex; flex-direction: column; gap: 12px; }
.model-picker-row { display: flex; align-items: flex-start; gap: 8px; }
/* 待添加清单：上游名 → 平台名 映射逐行就地编辑 */
.pending-section { display: flex; flex-direction: column; gap: 8px; }
.pending-header { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pending-title { font-size: 13px; color: var(--color-text-1); }
.pending-title b { color: rgb(var(--primary-6)); font-variant-numeric: tabular-nums; }
.pending-sub { font-size: 12px; color: var(--color-text-3); }
.pending-list {
  max-height: 300px;
  overflow-y: auto;
  border: 1px solid var(--color-border-2);
  border-radius: 6px;
}
.pending-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 20px minmax(0, 1fr) 160px 132px;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-top: 1px solid var(--color-border-1);
}
.pending-row:first-child { border-top: none; }
.pending-row-head {
  position: sticky;
  top: 0;
  z-index: 1;
  font-size: 12px;
  color: var(--color-text-3);
  background: var(--color-fill-1);
  padding-top: 4px;
  padding-bottom: 4px;
}
.pending-row.is-skip { opacity: 0.55; }
.pending-actions-head { text-align: right; }
/* 「再添一条」是复用的主入口，默认显示；只有空白行才引导填写 */
.pending-actions { display: flex; align-items: center; justify-content: flex-end; gap: 2px; }
.pending-arrow { text-align: center; color: var(--color-text-4); }
.pending-arrow.is-mapped { color: rgb(var(--primary-6)); font-weight: 700; }
.pending-status { min-width: 0; overflow: hidden; }
.pending-suggest { max-width: 100%; padding: 0 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pending-empty {
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-3);
  background: var(--color-fill-1);
  border-radius: 6px;
  padding: 12px;
  text-align: center;
}

/* === 规格能力声明配置弹窗（cap-*） ===
   局部主题变量：亮色选中文字用深一档青绿（#0f766e on 淡底 4.5+ 对比度），
   暗色切亮青（#2dd4bf），不靠 Arco 默认蓝 token。 */
.cap-body {
  --cap-accent: #0f766e;
  --cap-accent-border: #0d9488;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
body[data-theme='dark'] .cap-body {
  --cap-accent: #2dd4bf;
  --cap-accent-border: #14b8a6;
}
.cap-title { display: flex; align-items: center; gap: 8px; min-width: 0; --cap-accent: #0f766e; }
body[data-theme='dark'] .cap-title { --cap-accent: #2dd4bf; }
.cap-title-main { font-size: 16px; font-weight: 600; color: var(--ta-text-primary); flex-shrink: 0; }
/* 类别标识：图片/视频两套表单口径不同，标题处标明当前编辑的是哪套 */
.cap-title-cat {
  font-size: 12px;
  font-weight: 600;
  color: var(--cap-accent, #0f766e);
  border: 1px solid var(--cap-accent-border, #14b8a6);
  border-radius: 6px;
  padding: 0 6px;
  line-height: 18px;
  flex-shrink: 0;
}
.cap-title-model {
  font-size: 12px;
  font-weight: 600;
  color: var(--cap-accent, #0f766e);
  background: var(--ta-primary-light);
  border-radius: 6px;
  padding: 1px 8px;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 顶栏：模式分段 + 一句话说明 */
.cap-topbar { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.cap-topbar-tip { font-size: 12px; color: var(--color-text-3); line-height: 1.5; }

/* 分段控件（自制，避免 Arco RadioGroup 的蓝色圆点与品牌青绿打架） */
.cap-seg {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border-radius: 8px;
  background: var(--color-fill-2);
  flex-shrink: 0;
}
.cap-seg-block { display: flex; width: 100%; }
.cap-seg-btn {
  appearance: none;
  border: none;
  background: transparent;
  cursor: pointer;
  font-size: 13px;
  line-height: 22px;
  padding: 3px 12px;
  border-radius: 6px;
  color: var(--color-text-2);
  white-space: nowrap;
  transition: background 0.15s, color 0.15s;
}
.cap-seg-btn:hover { color: var(--cap-accent, #0f766e); }
.cap-seg-btn.is-active {
  background: var(--color-bg-1);
  color: var(--cap-accent, #0f766e);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.1);
}
.cap-seg-block .cap-seg-btn { flex: 1; padding-left: 8px; padding-right: 8px; }

/* 两列主区（视频）：左列画面/时长音频，右列参考素材；窄屏收敛为单列 */
.cap-grid-main { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.cap-col { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
/* 图片模型专属：画面规格整宽双列字段 + 下排「输出约束 / 图生图」等高双卡 */
.cap-image-layout { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.cap-image-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 18px; }
.cap-image-bottom { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: stretch; }
@media (max-width: 860px) {
  .cap-grid-main,
  .cap-image-fields,
  .cap-image-bottom { grid-template-columns: minmax(0, 1fr); }
}

/* 分卡容器：一卡一组维度 */
.cap-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--color-border-2);
  border-radius: 12px;
  background: var(--color-bg-1);
  min-width: 0;
}
.cap-card-head { display: flex; align-items: baseline; gap: 8px; }
.cap-card-title { font-size: 13px; font-weight: 600; color: var(--ta-text-primary); flex-shrink: 0; }
.cap-card-desc { font-size: 12px; color: var(--color-text-3); }

.cap-field { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
.cap-field-label { font-size: 12px; font-weight: 500; color: var(--ta-text-secondary); line-height: 18px; }
.cap-field-hint { margin-left: 4px; font-size: 11px; font-weight: 400; color: var(--color-text-3); }
.cap-field-note { font-size: 12px; color: var(--color-text-3); line-height: 1.5; }
.cap-grid-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.cap-grid-3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }

/* 多选 pill（分辨率 / 宽高比 / 参考角色） */
.cap-chips { display: flex; flex-wrap: wrap; gap: 6px; }
.cap-chip {
  appearance: none;
  cursor: pointer;
  font-size: 13px;
  line-height: 20px;
  padding: 4px 10px;
  border-radius: 8px;
  border: 1px solid var(--color-border-2);
  background: var(--color-bg-1);
  color: var(--color-text-2);
  transition: border-color 0.15s, color 0.15s, background 0.15s;
}
.cap-chip:hover { border-color: var(--cap-accent-border, #0d9488); color: var(--cap-accent, #0f766e); }
.cap-chip.is-on {
  border-color: var(--cap-accent-border, #0d9488);
  background: var(--ta-primary-light);
  color: var(--cap-accent, #0f766e);
  font-weight: 600;
}

/* 输入控件：圆角对齐 pill，前缀「自定义」灰色弱化 */
.cap-field :deep(.arco-input-wrapper),
.cap-field :deep(.arco-input-number),
.cap-field :deep(.arco-textarea-wrapper) { border-radius: 8px; }
.cap-field :deep(.arco-input-number) { width: 100%; }
.cap-prefix { font-size: 12px; color: var(--color-text-3); }

/* 时长区间 */
.cap-duration-row { display: flex; align-items: center; gap: 8px; max-width: 420px; }
.cap-duration-row :deep(.arco-input-number) { flex: 1; min-width: 0; width: auto; }
.cap-duration-sep,
.cap-duration-unit { font-size: 12px; color: var(--color-text-3); flex-shrink: 0; }

/* 参考素材开关行 */
.cap-ref-switch {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 8px 12px;
  border-radius: 10px;
  background: var(--color-fill-1);
}
.cap-ref-switch :deep(.arco-switch) { flex-shrink: 0; margin-top: 1px; }
.cap-ref-switch-text { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.cap-ref-switch-title { font-size: 13px; font-weight: 500; color: var(--ta-text-primary); line-height: 20px; }
.cap-ref-switch-desc { font-size: 12px; color: var(--color-text-3); line-height: 1.5; }

/* 提示 / 校验 */
.cap-notice { font-size: 12px; line-height: 1.6; border-radius: 8px; padding: 8px 12px; }
.cap-notice.is-warn {
  color: rgb(var(--orange-6));
  background: rgba(var(--orange-1), 0.6);
  border: 1px solid rgba(var(--orange-3), 0.5);
}
.cap-error { font-size: 12px; color: rgb(var(--red-6)); line-height: 1.5; }

/* JSON 高级模式 */
.cap-json-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.cap-json-tip { font-size: 12px; color: var(--color-text-3); line-height: 1.5; }
.cap-json-editor :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 12px;
  line-height: 1.6;
}
.cap-json-editor.is-invalid { border-color: rgb(var(--red-6)); }
.cap-json-ok { font-size: 12px; color: var(--color-text-3); line-height: 1.5; }

/* 底部实时摘要：按提交口径预览最终生效声明 */
.cap-summary {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--ta-primary-light);
  border: 1px solid rgba(13, 148, 136, 0.24);
  font-size: 12px;
}
.cap-summary.is-empty { background: var(--color-fill-1); border-color: var(--color-border-2); }
.cap-summary-label { flex-shrink: 0; font-weight: 600; color: var(--ta-text-primary); }
.cap-summary-value { flex: 1; min-width: 0; color: var(--ta-text-secondary); line-height: 1.5; word-break: break-word; }
.cap-summary-clear { flex-shrink: 0; }
/* 标签输入区：外观对齐 Arco 输入框（同样的边框/圆角/内边距），内部是标签 + 原生 input */
.tag-field {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 3px 8px;
  border: 1px solid var(--color-border-2);
  border-radius: 4px;
  background: var(--color-bg-2);
  cursor: text;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.tag-field.is-focus {
  border-color: rgb(var(--primary-6));
  box-shadow: 0 0 0 2px var(--color-primary-light-1);
}
.tag-field-input {
  flex: 1;
  min-width: 140px;
  border: none;
  outline: none;
  background: transparent;
  font-size: 14px;
  line-height: 24px;
  color: var(--color-text-1);
  padding: 0;
}
.tag-field-input::placeholder { color: var(--color-text-3); }
/* 标签多时输入框会变成多行，按钮跟第一行对齐而不是被拉高 */
.fetch-upstream-btn { flex-shrink: 0; }
.upstream-panel { display: flex; flex-direction: column; gap: 8px; }
.upstream-toolbar { display: flex; align-items: center; gap: 8px; }
.upstream-toolbar-gap { flex: 1; }
.upstream-meta { font-size: 12px; color: var(--color-text-3); }
/* JS 插件渠道支持清单提示：轻量信息条（弹窗内、录入区下方） */
.plugin-models-hint {
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-3);
  background: var(--color-fill-1);
  border-radius: 6px;
  padding: 6px 10px;
}
.plugin-models-hint b { color: var(--color-text-2); }
.upstream-error {
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-warning);
  background: var(--color-warning-light-1);
  border-radius: 6px;
  padding: 6px 10px;
}
.upstream-list {
  max-height: 220px;
  overflow-y: auto;
  border: 1px solid var(--color-border-2);
  border-radius: 6px;
  padding: 4px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 2px;
}
.upstream-item {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  padding: 4px 6px;
  border-radius: 4px;
  cursor: pointer;
  border: 1px solid transparent;
}
.upstream-item:hover { background: var(--color-fill-1); }
.upstream-item.is-pending {
  background: var(--color-primary-light-1);
  border-color: var(--color-primary-light-3);
}
/* 「已配置」只是提示可复用，仍然可点（上游名允许一对多），所以只做弱化不做禁用 */
.upstream-item.is-existing { opacity: 0.85; }
/* 选中标记：未选是浅色 +，已选是主色 ✓，一行内就能看出哪些已进输入框 */
.upstream-item-check {
  flex-shrink: 0;
  width: 12px;
  text-align: center;
  font-size: 12px;
  line-height: 1;
  color: var(--color-text-4);
}
.upstream-item-check.is-on { color: rgb(var(--primary-6)); font-weight: 700; }
.upstream-item-name {
  font-size: 12px;
  color: var(--color-text-1);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
  min-width: 0;
}
.upstream-item-tag {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-3);
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  padding: 0 4px;
  line-height: 16px;
}
.upstream-item-tag.is-warn { color: var(--color-warning-6); border-color: var(--color-warning-3); }
.upstream-item-tag.is-on { color: rgb(var(--primary-6)); border-color: var(--color-primary-light-3); }
.upstream-empty { font-size: 12px; color: var(--color-text-3); padding: 12px 0; text-align: center; }
</style>
