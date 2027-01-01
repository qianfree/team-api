<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import { IconLeft, IconRight, IconCheck, IconDown } from '@arco-design/web-vue/es/icon'
import type { FormInstance } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { usePluginOptions } from '@/composables/usePluginOptions'
import { filterProviderOption, providerCategoryMap, filterTypeOptionsByCategory, baseURLTypeOptions, upstreamProtocolOptions, upstreamProtocolHelp, protocolConfigurableTypes, defaultUpstreamProtocol, endpointOverrideTypes, endpointOverrideFields, endpointOverrideHelp, aggregateProviderTypes } from '@/constants/channel'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'created'): void
}>()

const message = Message

// ── 步骤状态：1 基本信息（必填）/ 2 高级配置（全可选，可直接创建） ──
const step = ref(1)
const submitting = ref(false)
const formRef = ref<FormInstance>()

const formRules = computed(() => ({
  name: [{ required: true, message: tr('channel.create.nameRequired') }],
  type: [{ required: true, message: tr('channel.create.typeRequired') }],
  api_key: [{ required: true, message: tr('channel.create.keyRequired') }],
  // JS 任务插件渠道必须绑定具体插件（type=43），其余类型无此项
  ...(form.type === 43 ? { plugin_key: [{ required: true, message: tr('channel.create.pluginRequired') }] } : {}),
}))

const providerDefaultURLs: Record<number, string> = {
  1: 'https://api.openai.com',
  2: 'https://api.anthropic.com',
  3: 'https://generativelanguage.googleapis.com',
  4: 'https://dashscope.aliyuncs.com',
  6: 'https://hunyuan.tencentcloudapi.com',
  7: 'https://open.bigmodel.cn',
  8: 'https://api.deepseek.com',
  9: 'https://api.moonshot.cn',
  10: 'https://ark.cn-beijing.volces.com/api',
  11: 'https://bedrock-runtime.us-east-1.amazonaws.com',
  12: 'https://{resource}.openai.azure.com',
  13: 'https://us-central1-aiplatform.googleapis.com',
  15: 'https://api.mistral.ai',
  16: 'https://api.x.ai',
  18: 'https://api.lingyiwanwu.com',
  19: 'https://qianfan.baidubce.com',
  20: 'https://api.cloudflare.com',
  22: 'http://localhost:11434',
  25: 'https://api.siliconflow.cn',
  26: 'https://spark-api-open.xf-yun.com',
  27: 'https://openrouter.ai/api',
  28: 'http://localhost:9997',
  29: 'https://api.minimax.chat',
  30: '',
  34: '',
  35: 'https://chatgpt.com',
  41: '', // New API：自引用聚合渠道，无默认地址
  42: '', // Sub2API：需自行填写实例地址
  44: '', // Team API：需自行填写实例地址
}

const formDefaults = { name: '', type: 1, base_url: '', base_url_type: '', upstream_protocol: 'dual', endpoint_overrides: { chat_completions: '', claude_messages: '', responses: '' } as Record<string, string>, api_key: '', priority: 0, weight: 100, max_concurrency: 100, tier: 'primary', strict_capacity: false, test_model: '', remark: '', status: 'active', use_proxy: false, plugin_key: '' }
const form = reactive({ ...formDefaults, endpoint_overrides: { ...formDefaults.endpoint_overrides } })

const tierOptions = [
  { label: tr('channel.create.tierPrimary'), value: 'primary' },
  { label: tr('channel.create.tierSecondary'), value: 'secondary' },
  { label: tr('channel.create.tierReserve'), value: 'reserve' },
]

// 端点覆盖：标准渠道（默认路径）用不到，默认折叠为一行摘要，
// 只有非标上游需要时再展开填三个路径，避免第一步被三个空输入框拉长
const endpointExpanded = ref(false)
const overriddenEndpointCount = computed(() =>
  endpointOverrideFields.filter(f => (form.endpoint_overrides[f.key] || '').trim()).length
)

// 每次打开弹窗整体复位：表单默认值 + 回到第一步
//（嵌套对象浅拷贝会共享引用，端点覆盖需显式重置）
watch(() => props.visible, (v) => {
  if (!v) return
  Object.assign(form, formDefaults)
  form.endpoint_overrides = { ...formDefaults.endpoint_overrides }
  endpointExpanded.value = false
  providerCategory.value = 'basic'
  step.value = 1
})

// === 供应商分类胶囊（分类过滤 + 联动类型下拉） ===
const providerCategory = ref('basic')
const typeOptions = computed(() => filterTypeOptionsByCategory(providerCategory.value))
// 切换分类：当前类型不在分类内时回落到首个选项（单选项分类即自动选中）；
// form.type 变化会触发下面的 watch，插件加载/清理由它接管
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
  // 上游协议随类型联动：可配置类型落默认值（OpenAI→dual / Codex→responses），
  // 不可配置类型清空（后端会拒绝非 1/35 类型携带该字段）
  form.upstream_protocol = protocolConfigurableTypes.includes(t) ? defaultUpstreamProtocol(t) : ''
  // 端点覆盖仅白名单类型可配置，切走时清空残留（后端会拒绝非白名单类型携带该字段）
  if (!endpointOverrideTypes.includes(t)) {
    endpointOverrideFields.forEach(f => { form.endpoint_overrides[f.key] = '' })
    endpointExpanded.value = false
  }
})

// ── 向导流转 ──
async function goNext() {
  // 全量校验：第二步字段均无必填规则，实际拦的只有第一步必填项
  const errors = await formRef.value?.validate()
  if (errors) return
  step.value = 2
}

function goPrev() {
  step.value = 1
}

async function handleSubmit() {
  // 两个步骤的「创建」入口共用：提交前全量校验必填项；
  // 若在第二步发现第一步的错误（如经步骤条跳转绕过校验），跳回第一步让错误可见
  // （步骤体用 v-show：字段始终挂载，这里的 validate 才能覆盖第一步必填项）
  const errors = await formRef.value?.validate()
  if (errors) { step.value = 1; return }
  submitting.value = true
  try {
    // 端点覆盖仅白名单类型提交（后端拒绝非白名单类型携带该字段）；白名单内剥掉空值
    const payload: Record<string, unknown> = { ...form }
    if (endpointOverrideTypes.includes(form.type)) {
      const cleaned: Record<string, string> = {}
      endpointOverrideFields.forEach(f => {
        const v = (form.endpoint_overrides[f.key] || '').trim()
        if (v) cleaned[f.key] = v
      })
      payload.endpoint_overrides = cleaned
    } else {
      delete payload.endpoint_overrides
    }
    await request.post('/admin/channels', payload)
    message.success(tr('channel.create.created'))
    emit('update:visible', false)
    emit('created')
  } catch { /* interceptor handles error toast */ } finally { submitting.value = false }
}
</script>

<template>
  <AModal
    :visible="props.visible"
    :title="$t('channel.list.create')"
    :width="920"
    :mask-closable="false"
    :footer="false"
    @update:visible="(v: boolean) => emit('update:visible', v)"
  >
    <AForm ref="formRef" :model="form" :rules="formRules" :auto-label-width="true" layout="vertical">
      <ASteps :current="step" size="small" class="wizard-steps" change-on-click>
        <AStep>{{ $t('channel.create.stepBasic') }}</AStep>
        <AStep>{{ $t('channel.create.stepAdvanced') }}</AStep>
      </ASteps>

      <!-- 步骤 1：基本信息（必填 + 核心连接）。用 v-show 而非 v-if：字段常驻挂载，
           提交时的兜底校验才能覆盖第一步必填项 -->
      <div v-show="step === 1" class="step-body">
        <!-- 供应商分类胶囊：过滤下方类型下拉（模式切换） -->
        <div class="provider-capsules">
          <span class="provider-capsules__label">{{ $t('channel.create.category') }}</span>
          <ARadioGroup v-model="providerCategory" type="button" size="small">
            <ARadio v-for="(cat, key) in providerCategoryMap" :key="key" :value="key">{{ cat.label }}</ARadio>
          </ARadioGroup>
        </div>
        <ARow :gutter="16">
          <ACol :span="12">
            <AFormItem field="name" :label="$t('channel.create.name')" required><AInput v-model="form.name" :placeholder="$t('channel.create.namePlaceholder')" /></AFormItem>
          </ACol>
          <ACol :span="12">
            <AFormItem field="type" :label="$t('channel.create.providerType')" required>
              <!-- 上游协议内联在类型后面（OpenAI/Codex 才出现），语义说明收进 Tooltip 免占行 -->
              <div style="display:flex;gap:8px;width:100%">
                <ASelect v-model="form.type" :options="typeOptions" :placeholder="$t('channel.create.searchOrSelect')" allow-search :filter-option="filterProviderOption" style="flex:1" />
                <ATooltip v-if="protocolConfigurableTypes.includes(form.type)" :content="upstreamProtocolHelp(form.type)" position="top">
                  <ASelect
                    v-model="form.upstream_protocol"
                    :options="upstreamProtocolOptions"
                    :disabled="form.type === 35"
                    style="width: 128px; flex-shrink: 0"
                  />
                </ATooltip>
              </div>
            </AFormItem>
          </ACol>
        </ARow>
        <AFormItem v-if="form.type === 43" field="plugin_key" :label="$t('channel.create.bindPlugin')" required>
          <ASelect
            v-model="form.plugin_key"
            :options="pluginOptions"
            :placeholder="$t('channel.create.pluginPlaceholder')"
            allow-search
          />
          <template #extra>
            <span style="color:var(--color-text-3);font-size:12px">
              ⓘ {{ $t('channel.create.pluginRouteHint', { key: form.plugin_key || '{plugin_key}' }) }}
            </span>
          </template>
        </AFormItem>
        <AFormItem label="Base URL">
          <div class="base-url-row">
            <ASelect
              v-if="form.type !== 43"
              v-model="form.base_url_type"
              :options="baseURLTypeOptions"
              style="width: 130px; flex-shrink: 0"
            />
            <AInput
              v-model="form.base_url"
              :placeholder="form.type === 43
                ? $t('channel.create.pluginUrlPlaceholder')
                : (providerDefaultURLs[form.type] || (aggregateProviderTypes.includes(form.type)
                  ? $t('channel.create.aggregateUrlPlaceholder')
                  : 'https://api.openai.com'))"
              style="flex: 1"
            />
          </div>
          <template #extra>
            <span v-if="providerDefaultURLs[form.type]" style="color:var(--color-text-3);font-size:12px">
              {{ form.base_url ? $t('channel.create.leaveEmptyForDefault') : $t('channel.create.useDefaultUrl', { url: providerDefaultURLs[form.type] }) }}
            </span>
            <span v-if="form.type !== 43" style="color:var(--color-text-3);font-size:12px;display:block">
              ⓘ {{ $t('channel.create.baseUrlHint') }}
            </span>
            <span v-if="endpointOverrideTypes.includes(form.type)" style="color:var(--color-text-3);font-size:12px;display:block">
              ⓘ {{ $t('channel.create.endpointHint') }}
            </span>
          </template>
        </AFormItem>
        <AFormItem field="api_key" label="API Key" required>
          <AInput v-model="form.api_key" type="textarea" :auto-size="{ minRows: 1, maxRows: 4 }" placeholder="sk-xxxx..." />
        </AFormItem>
        <!-- 端点覆盖：仅白名单类型渲染；默认折叠为一行摘要，展开后才显示三个路径输入框 -->
        <div v-if="endpointOverrideTypes.includes(form.type)" class="endpoint-override">
          <button
            type="button"
            class="endpoint-override__header"
            :aria-expanded="endpointExpanded"
            @click="endpointExpanded = !endpointExpanded"
          >
            <span class="endpoint-override__title">{{ $t('channel.create.endpointOverride') }}<span class="endpoint-override__tag">{{ $t('channel.create.optional') }}</span></span>
            <span class="endpoint-override__summary">
              {{ overriddenEndpointCount ? $t('channel.create.overriddenCount', { count: overriddenEndpointCount }) : $t('channel.create.useDefaultPath') }}
            </span>
            <span class="endpoint-override__toggle">
              {{ endpointExpanded ? $t('layout.filter.collapse') : $t('channel.create.configure') }}
              <IconDown class="endpoint-override__arrow" :class="{ 'is-open': endpointExpanded }" />
            </span>
          </button>
          <div v-show="endpointExpanded" class="endpoint-override__body">
            <div v-for="f in endpointOverrideFields" :key="f.key" class="endpoint-override__row">
              <span class="endpoint-override__label">{{ f.label }}</span>
              <AInput v-model="form.endpoint_overrides[f.key]" :placeholder="f.placeholder" allow-clear style="flex: 1" />
            </div>
            <div class="endpoint-override__help">ⓘ {{ endpointOverrideHelp }}</div>
          </div>
        </div>
      </div>

      <!-- 步骤 2：高级配置（全部可选，保持默认可直接创建） -->
      <div v-show="step === 2" class="step-body">
        <div class="step-hint">{{ $t('channel.create.stepHint') }}</div>
        <div class="form-group-title">{{ $t('channel.create.groupDispatch') }}</div>
        <ARow :gutter="16">
          <ACol :span="6">
            <AFormItem :label="$t('channel.create.tier')">
              <ASelect v-model="form.tier" :options="tierOptions" />
              <template #extra><span class="field-help">{{ $t('channel.create.tierHelp') }}</span></template>
            </AFormItem>
          </ACol>
          <ACol :span="6">
            <AFormItem :label="$t('channel.create.weight')">
              <AInputNumber v-model="form.weight" :min="0" :max="100" class="w-full" />
              <template #extra><span class="field-help">{{ $t('channel.create.weightHelp') }}</span></template>
            </AFormItem>
          </ACol>
          <ACol :span="6">
            <AFormItem :label="$t('channel.create.maxConcurrency')">
              <AInputNumber v-model="form.max_concurrency" :min="0" class="w-full" />
              <template #extra><span class="field-help">{{ $t('channel.create.maxConcurrencyHelp') }}</span></template>
            </AFormItem>
          </ACol>
          <ACol :span="6">
            <AFormItem :label="$t('channel.create.strictCapacity')">
              <ASwitch v-model="form.strict_capacity" />
              <template #extra><span class="field-help">{{ $t('channel.create.strictCapacityHelp') }}</span></template>
            </AFormItem>
          </ACol>
        </ARow>
        <div class="form-group-title">{{ $t('channel.create.groupOther') }}</div>
        <ARow :gutter="16">
          <ACol :span="8">
            <AFormItem :label="$t('channel.status.label')">
              <ASelect v-model="form.status" :options="[{ label: $t('monitor.state.enabled'), value: 'active' }, { label: $t('monitor.state.disabled'), value: 'disabled' }, { label: $t('channel.status.testing'), value: 'testing' }]" />
            </AFormItem>
          </ACol>
          <ACol :span="8">
            <AFormItem :label="$t('channel.create.testModel')"><AInput v-model="form.test_model" placeholder="gpt-4o-mini" /></AFormItem>
          </ACol>
          <ACol :span="8">
            <AFormItem :label="$t('channel.create.useProxy')">
              <ASwitch v-model="form.use_proxy" />
              <template #extra><span class="field-help">{{ $t('channel.create.useProxyHelp') }}</span></template>
            </AFormItem>
          </ACol>
        </ARow>
        <AFormItem :label="$t('channel.create.remark')"><AInput v-model="form.remark" type="textarea" :auto-size="{ minRows: 2, maxRows: 4 }" :placeholder="$t('channel.create.remarkPlaceholder')" /></AFormItem>
      </div>

      <!-- 向导底部：第一步 [取消/高级配置/创建]，第二步 [上一步/创建] -->
      <div class="wizard-footer">
        <template v-if="step === 1">
          <AButton @click="emit('update:visible', false)">{{ $t('common.action.cancel') }}</AButton>
          <AButton @click="goNext"><template #icon><IconRight /></template>{{ $t('channel.create.stepAdvanced') }}</AButton>
          <AButton type="primary" :loading="submitting" @click="handleSubmit">{{ $t('channel.action.create') }}</AButton>
        </template>
        <template v-else>
          <AButton @click="goPrev"><template #icon><IconLeft /></template>{{ $t('channel.create.prev') }}</AButton>
          <AButton type="primary" :loading="submitting" @click="handleSubmit"><template #icon><IconCheck /></template>{{ $t('channel.list.create') }}</AButton>
        </template>
      </div>
    </AForm>
  </AModal>
</template>

<style scoped>
.wizard-steps {
  margin-bottom: 20px;
}
.step-body {
  display: flex;
  flex-direction: column;
}
/* 第二步顶部轻提示：弱化强调，避免与表单字段抢注意力 */
.step-hint {
  margin-bottom: 12px;
  font-size: 12px;
  color: var(--color-text-3);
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
.wizard-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--ta-border-lighter, var(--color-border-2));
}
/* 端点覆盖：默认折叠为一行摘要条（浅色底与分类胶囊同风格），展开后显示三行路径输入 */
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
</style>
