<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import request from '@/utils/request'
import { tr } from '@/i18n'

// 分析配置抽屉（手写界面而非设置页通用渲染——布局自由、可内嵌连通性测试
// 与公网地址警示这两个通用表单做不到的能力）。
//
// 字段清单与后端设置注册表（internal/logic/common/settings_registry.go 的
// ai_analysis_* 键）一一对应，后端增删字段时需同步本组件。读写走功能自有的
// 配置端点（/admin/ai-analysis/config，sys_options 存储）：加密字段
// （ai_analysis_api_key）回显为掩码，留空/保持掩码提交即不改动现值。

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'saved'): void
}>()

// 与后端 ConfigSchema Default 一致的本地默认值
const defaults = () => ({
  ai_analysis_base_url: '',
  ai_analysis_endpoint_mode: 'base',
  ai_analysis_api_key: '',
  ai_analysis_model: '',
  ai_analysis_timeout_ms: 60000,
  ai_analysis_max_tokens: 4096,
  ai_analysis_agent_prompt: '',
  ai_analysis_units_per_batch: 6,
  ai_analysis_snippet_max_len: 4000,
  ai_analysis_custom_rules: '',
  ai_analysis_patrol_enabled: false,
  ai_analysis_patrol_cron: '0 3 * * *',
  ai_analysis_patrol_scope: '{"tenants":[]}',
  ai_analysis_patrol_window_h: 24,
  ai_analysis_retention_days: 90,
})

const loading = ref(false)
const saving = ref(false)
const form = reactive(defaults())

const endpointModeOptions = [
  { label: tr('security.config.endpointModeBase'), value: 'base' },
  { label: tr('security.config.endpointModeFull'), value: 'full' },
]

// 智能体提示词占位示例（两行，含换行）
const agentPromptPlaceholder = tr('security.config.agentPromptPlaceholder')

watch(
  () => props.visible,
  (visible) => {
    if (visible) load()
  },
)

async function load() {
  loading.value = true
  Object.assign(form, defaults())
  try {
    const res: any = await request.get('/admin/ai-analysis/config')
    const items: any[] = res.data?.data?.list || []
    // 掩码值原样回显：提交掩码 = 保持现值；未配置的键用本地默认
    for (const item of items) {
      if (item.value !== undefined && item.value !== null && (form as any)[item.key] !== undefined) {
        ;(form as any)[item.key] = item.value
      }
    }
  } catch {
    Message.error(tr('security.config.loadFailed'))
    emit('update:visible', false)
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    await request.put('/admin/ai-analysis/config', { settings: { ...form } })
    Message.success(tr('security.config.savedMsg'))
    emit('saved')
  } catch {
    // 拦截器已提示
  } finally {
    saving.value = false
  }
}

// ── 公网地址警示：分析内容是敏感数据，端点指向公网时提示二次泄露风险 ────────

function isPrivateHost(url: string): boolean {
  try {
    const host = new URL(url).hostname
    if (host === 'localhost' || host.endsWith('.local') || host.endsWith('.internal') || host.endsWith('.lan')) {
      return true
    }
    return /^127\./.test(host) || /^10\./.test(host) || /^192\.168\./.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\./.test(host)
  } catch {
    return true // 非法 URL 不警示（保存/测试时会有明确报错）
  }
}

const publicEndpointWarn = computed(() => {
  const url = String(form.ai_analysis_base_url || '').trim()
  if (!url) return false
  return !isPrivateHost(url)
})

// ── 连通性测试：测的是【已保存】的配置（后端从库加载），表单改动需保存后测试 ──

const testing = ref(false)
const testResult = ref<any>(null)

async function testConnection() {
  testing.value = true
  testResult.value = null
  try {
    const res: any = await request.post('/admin/ai-analysis/test')
    testResult.value = res.data?.data || null
  } catch {
    testResult.value = null
  } finally {
    testing.value = false
  }
}
</script>

<template>
  <ADrawer
    :visible="visible"
    :title="$t('security.config.title')"
    :width="620"
    unmount-on-close
    @update:visible="emit('update:visible', $event)"
    @cancel="emit('update:visible', false)"
  >
    <ASpin :loading="loading" style="width: 100%">
      <AForm :model="form" layout="vertical">
        <!-- ── 分析 AI 连接 ── -->
        <div class="group-title">{{ $t('security.config.groupConnection') }}</div>
        <div class="grid2">
          <AFormItem :label="$t('security.config.labelEndpoint')" required
            :extra="$t('security.config.endpointExtra')">
            <AInput v-model="form.ai_analysis_base_url" :placeholder="$t('security.config.endpointPlaceholder')" allow-clear />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelEndpointMode')"
            :extra="$t('security.config.endpointModeExtra')">
            <ASelect v-model="form.ai_analysis_endpoint_mode" :options="endpointModeOptions" />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelApiKey')"
            :extra="form.ai_analysis_api_key ? $t('security.config.apiKeyConfigured') : $t('security.config.apiKeyEmpty')">
            <AInputPassword v-model="form.ai_analysis_api_key" allow-clear />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelModel')" required :extra="$t('security.config.modelExtra')">
            <AInput v-model="form.ai_analysis_model" :placeholder="$t('security.config.modelPlaceholder')" allow-clear />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelTimeout')">
            <AInputNumber v-model="form.ai_analysis_timeout_ms" :min="1000" :step="1000" style="width: 100%" />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelMaxTokens')" :extra="$t('security.config.maxTokensExtra')">
            <AInputNumber v-model="form.ai_analysis_max_tokens" :min="64" :step="256" style="width: 100%" />
          </AFormItem>
        </div>
        <AAlert v-if="publicEndpointWarn" type="warning" class="mb-16">
          {{ $t('security.config.publicWarn') }}
        </AAlert>

        <!-- ── 连通性测试 ── -->
        <div class="conn-test">
          <AButton size="small" :loading="testing" @click="testConnection">{{ $t('security.config.testConnection') }}</AButton>
          <span class="field-help">
            <I18nT keypath="security.config.testHelp" tag="span" scope="global">
              <template #saved><strong>{{ $t('security.config.testHelpSaved') }}</strong></template>
            </I18nT>
          </span>
          <template v-if="testResult">
            <ATag v-if="testResult.ok" color="green" size="small">
              {{ $t('security.config.testOkMeta', { latency: testResult.latency_ms, tokens: testResult.tokens_used }) }}
            </ATag>
            <ATag v-else color="red" size="small">{{ $t('security.config.testFail', { error: testResult.error || $t('security.common.unknownReason') }) }}</ATag>
          </template>
        </div>

        <!-- ── 智能体提示词 ── -->
        <div class="group-title">{{ $t('security.config.groupPrompt') }}</div>
        <AFormItem :label="$t('security.config.labelAgentPrompt')"
          :extra="$t('security.config.agentPromptExtra')">
          <ATextarea
            v-model="form.ai_analysis_agent_prompt"
            :auto-size="{ minRows: 6, maxRows: 16 }"
            :placeholder="agentPromptPlaceholder"
            allow-clear
          />
        </AFormItem>

        <!-- ── 分析行为 ── -->
        <div class="group-title">{{ $t('security.config.groupBehavior') }}</div>
        <div class="grid2">
          <AFormItem :label="$t('security.config.labelBatch')" :extra="$t('security.config.batchExtra')">
            <AInputNumber v-model="form.ai_analysis_units_per_batch" :min="1" style="width: 100%" />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelSnippetLen')" :extra="$t('security.config.snippetExtra')">
            <AInputNumber v-model="form.ai_analysis_snippet_max_len" :min="200" :step="200" style="width: 100%" />
          </AFormItem>
        </div>
        <AFormItem :label="$t('security.config.labelRules')" :extra="$t('security.config.rulesExtra')">
          <ATextarea
            v-model="form.ai_analysis_custom_rules"
            :auto-size="{ minRows: 3, maxRows: 8 }"
            :placeholder="$t('security.config.rulesPlaceholder')"
            allow-clear
          />
        </AFormItem>

        <!-- ── 定时巡查 ── -->
        <div class="group-title">{{ $t('security.config.groupPatrol') }}</div>
        <div class="grid2">
          <AFormItem :label="$t('security.config.labelPatrolEnabled')" :extra="$t('security.config.patrolExtra')">
            <ASwitch v-model="form.ai_analysis_patrol_enabled" />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelPatrolWindow')" :extra="$t('security.config.windowExtra')">
            <AInputNumber v-model="form.ai_analysis_patrol_window_h" :min="1" style="width: 100%" />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelPatrolCron')" :extra="$t('security.config.cronExtra')">
            <AInput v-model="form.ai_analysis_patrol_cron" placeholder="0 3 * * *" allow-clear />
          </AFormItem>
          <AFormItem :label="$t('security.config.labelRetention')" :extra="$t('security.config.retentionExtra')">
            <AInputNumber v-model="form.ai_analysis_retention_days" :min="1" style="width: 100%" />
          </AFormItem>
        </div>
        <AFormItem :label="$t('security.config.labelScope')" :extra="$t('security.config.scopeExtra')">
          <ATextarea
            v-model="form.ai_analysis_patrol_scope"
            :auto-size="{ minRows: 2, maxRows: 4 }"
            placeholder='{"tenants":[]}'
          />
        </AFormItem>
      </AForm>
    </ASpin>

    <template #footer>
      <ASpace>
        <AButton @click="emit('update:visible', false)">{{ $t('common.action.cancel') }}</AButton>
        <AButton type="primary" :loading="saving" @click="save">{{ $t('security.config.save') }}</AButton>
      </ASpace>
    </template>
  </ADrawer>
</template>

<style scoped>
.group-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-2);
  margin: 4px 0 12px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--color-border-2);
}

.group-title:not(:first-child) {
  margin-top: 20px;
}

.grid2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 16px;
}

@media (max-width: 640px) {
  .grid2 {
    grid-template-columns: 1fr;
  }
}

.field-help {
  font-size: 12px;
  color: var(--color-text-3);
  margin-top: 2px;
  line-height: 1.5;
}

.conn-test {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin: 12px 0 4px;
}

.mb-16 {
  margin-bottom: 16px;
}
</style>
