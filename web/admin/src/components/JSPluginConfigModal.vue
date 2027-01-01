<script setup lang="ts">
// JS 任务插件配置弹窗：manifest.config[] 驱动渲染（分组小节 + 双列网格 + 加密字段
// 密码输入 + 掩码保持语义）。与 Go 插件的 PluginConfigModal 同形态；差异仅在
// API 路径与取值方式——JS 插件的 config-schema 响应已内联当前值（加密掩码），
// 单请求即可，无需再查详情。
import { computed, ref, watch } from 'vue'
import { Button, Input, Message } from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import { I18nT } from 'vue-i18n'
import request from '@/utils/request'
import { tr } from '@/i18n'

const props = defineProps<{
  visible: boolean
  pluginKey: string
  title?: string
}>()
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'saved'): void
}>()

type Field = {
  key: string
  label: string
  type: string
  default?: any
  options?: string[]
  required?: boolean
  description?: string
  encrypted?: boolean
  group?: string
  half_width?: boolean
  value?: any
}

const loading = ref(false)
const submitting = ref(false)
const schema = ref<Field[]>([])
const form = ref<Record<string, any>>({})
const keyword = ref('')

// 加密字段的初始值（掩码或空），用于判断「值被用户改过没有」
const encryptedInitial = ref<Record<string, string>>({})

watch(
  () => [props.visible, props.pluginKey] as const,
  ([visible]) => {
    if (visible && props.pluginKey) load()
  },
)

async function load() {
  loading.value = true
  form.value = {}
  schema.value = []
  keyword.value = ''
  try {
    const res: any = await request.get(`/admin/js-plugins/${props.pluginKey}/config-schema`)
    const list: Field[] = res.data?.data?.list || []
    schema.value = list
    const next: Record<string, any> = {}
    const initial: Record<string, string> = {}
    for (const field of list) {
      // 值已内联（加密字段为掩码/空串）；掩码提交=不改动现值
      let v: any = field.value ?? field.default ?? ''
      // int 字段归一为数字：AInputNumber 必须绑数字值（字符串值会导致无法输入），
      // 后端 Default/Value 契约是 any，manifest 把默认值写成字符串数字时会踩坑
      if (field.type === 'int') v = Number(v) || 0
      // json 字段的服务端值是解析后的对象/数组：必须 stringify 成文本才能在
      // textarea 中编辑；提交侧再 parse 还原（见 buildSubmitPayload）
      if (field.type === 'json' && v !== null && v !== undefined && typeof v !== 'string') {
        v = JSON.stringify(v, null, 2)
      }
      next[field.key] = v
      if (field.encrypted) initial[field.key] = String(v ?? '')
    }
    form.value = next
    encryptedInitial.value = initial
  } catch {
    emit('update:visible', false)
  } finally {
    loading.value = false
  }
}

const filteredSchema = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return schema.value
  return schema.value.filter((f) =>
    [f.key, f.label, f.group, f.description].join(' ').toLowerCase().includes(kw),
  )
})

const groupedSchema = computed(() => {
  const groups: { name: string; fields: Field[] }[] = []
  const index = new Map<string, { name: string; fields: Field[] }>()
  for (const field of filteredSchema.value) {
    const name = field.group || ''
    let group = index.get(name)
    if (!group) {
      group = { name, fields: [] }
      index.set(name, group)
      groups.push(group)
    }
    group.fields.push(field)
  }
  return groups
})

const fieldCount = computed(() => schema.value.length)
const encryptedCount = computed(() => schema.value.filter((f) => f.encrypted).length)

function isWideField(field: Field): boolean {
  if (field.half_width) return false
  return field.type === 'string' || field.type === 'json' || field.type === 'text'
}

// 弹窗标题：调用方未传 title 时按「配置 - 插件 key」生成
const modalTitle = computed(() => props.title || tr('channel.jsPlugin.title', { name: props.pluginKey }))

// 加密字段状态：已配置（掩码）/ 本次已改写 / 尚未配置
function encryptedState(field: Field): 'set' | 'changed' | 'empty' {
  const current = String(form.value[field.key] ?? '')
  if (current && current !== encryptedInitial.value[field.key]) return 'changed'
  if (encryptedInitial.value[field.key]) return 'set'
  return 'empty'
}

function validate(): string | null {
  for (const field of schema.value) {
    const v = form.value[field.key]
    if (field.required && (v === '' || v === null || v === undefined)) {
      return tr('channel.jsPlugin.fieldRequired', { field: field.label })
    }
    if (field.type === 'json' && typeof v === 'string' && v.trim()) {
      try {
        JSON.parse(v)
      } catch (e: any) {
        return tr('channel.jsPlugin.invalidJson', { field: field.label, err: e?.message || '' })
      }
    }
  }
  return null
}

// 构造提交载荷：json 字段的 textarea 文本 parse 还原为对象/数组再提交——
// 直接提交字符串会被后端二次 Marshal 成字符串字面量（后端已兼容透传合法 JSON
// 文本，这里仍还原为结构化值，保证 GetConfigView 回显与 modelsFromConfig 解析口径一致）
function buildSubmitPayload(): Record<string, any> {
  const payload: Record<string, any> = {}
  for (const field of schema.value) {
    const v = form.value[field.key]
    if (field.type === 'json' && typeof v === 'string' && v.trim()) {
      try {
        payload[field.key] = JSON.parse(v)
      } catch {
        payload[field.key] = v // validate 已拦截非法 JSON，这里不可达，保守兜底
      }
    } else {
      payload[field.key] = v
    }
  }
  return payload
}

async function submit(): Promise<boolean> {
  const err = validate()
  if (err) {
    Message.error(err)
    return false
  }
  submitting.value = true
  try {
    await request.put(`/admin/js-plugins/${props.pluginKey}/config`, { config: buildSubmitPayload() })
    Message.success(tr('channel.jsPlugin.saved'))
    emit('update:visible', false)
    emit('saved')
    return true
  } catch {
    // 拦截器已提示
    return false
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <AModal
    :visible="visible"
    :title="modalTitle"
    :mask-closable="false"
    :width="720"
    :ok-loading="submitting"
    :on-before-ok="submit"
    @update:visible="emit('update:visible', $event)"
    @cancel="emit('update:visible', false)"
  >
    <div v-if="fieldCount" class="cfg-head">
      <I18nT
        v-if="encryptedCount"
        keypath="channel.jsPlugin.headSummary"
        tag="div"
        class="cfg-head__text"
        scope="global"
      >
        <template #total><strong>{{ fieldCount }}</strong></template>
        <template #encrypted><strong>{{ encryptedCount }}</strong></template>
      </I18nT>
      <I18nT v-else keypath="channel.jsPlugin.headSummaryNoEnc" tag="div" class="cfg-head__text" scope="global">
        <template #total><strong>{{ fieldCount }}</strong></template>
      </I18nT>
      <Input
        v-if="fieldCount > 8"
        v-model="keyword"
        class="cfg-search"
        size="small"
        allow-clear
        :placeholder="$t('channel.jsPlugin.searchPlaceholder')"
      >
        <template #prefix><IconSearch /></template>
      </Input>
    </div>

    <ASpin :loading="loading" style="width: 100%">
      <AForm v-if="groupedSchema.length" :model="form" layout="vertical">
        <template v-for="group in groupedSchema" :key="group.name || '__default__'">
          <div v-if="group.name" class="config-group-title">
            {{ group.name }}
            <span class="config-group-count">{{ group.fields.length }}</span>
          </div>
          <div class="config-grid">
            <AFormItem
              v-for="field in group.fields"
              :key="field.key"
              :class="isWideField(field) ? 'config-wide' : ''"
              :label="field.label"
              :required="field.required"
              :extra="field.description"
            >
              <AInput
                v-if="field.type === 'string' && !field.encrypted"
                v-model="form[field.key]"
                allow-clear
              />
              <AInputPassword
                v-else-if="field.type === 'string' && field.encrypted"
                v-model="form[field.key]"
                allow-clear
                :placeholder="encryptedState(field) === 'set' ? $t('channel.jsPlugin.encryptedSetPlaceholder') : $t('channel.jsPlugin.encryptedEmptyPlaceholder')"
              />
              <AInputNumber
                v-else-if="field.type === 'int'"
                v-model="form[field.key]"
                style="width: 100%"
              />
              <ASwitch
                v-else-if="field.type === 'bool'"
                v-model="form[field.key]"
              />
              <ASelect
                v-else-if="field.type === 'select'"
                v-model="form[field.key]"
                :options="field.options?.map((o: string) => ({ label: o, value: o }))"
              />
              <ATextarea
                v-else-if="field.type === 'json'"
                v-model="form[field.key]"
                class="cfg-json"
                :auto-size="{ minRows: 3, maxRows: 8 }"
                placeholder="{ }"
              />
              <ATextarea
                v-else-if="field.type === 'text'"
                v-model="form[field.key]"
                :auto-size="{ minRows: 6, maxRows: 16 }"
                allow-clear
              />
              <AInput v-else v-model="form[field.key]" allow-clear />

              <div v-if="field.encrypted" class="config-encrypted-hint">
                <span class="config-dot" :class="`is-${encryptedState(field)}`" />
                <template v-if="encryptedState(field) === 'changed'">{{ $t('channel.jsPlugin.encryptedChanged') }}</template>
                <template v-else-if="encryptedState(field) === 'set'">{{ $t('channel.jsPlugin.encryptedSet') }}</template>
                <template v-else>{{ $t('channel.jsPlugin.encryptedEmpty') }}</template>
              </div>
            </AFormItem>
          </div>
        </template>
      </AForm>
      <AEmpty v-else :description="fieldCount ? $t('channel.jsPlugin.noMatch') : $t('channel.jsPlugin.empty')" />
    </ASpin>

    <div v-if="fieldCount" class="cfg-foot">
      <Button v-if="keyword" size="mini" type="text" @click="keyword = ''">{{ $t('channel.jsPlugin.clearSearch') }}</Button>
      <span>{{ $t('channel.jsPlugin.defaultHint') }}</span>
    </div>
  </AModal>
</template>

<style scoped>
.cfg-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
  padding: 9px 12px;
  border-radius: 8px;
  background: var(--color-fill-1);
  font-size: 12.5px;
  color: var(--color-text-3);
}

.cfg-head__text strong {
  color: var(--color-text-1);
  font-weight: 600;
}

.cfg-search {
  width: 180px;
  flex-shrink: 0;
}

.config-group-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-2);
  margin: 4px 0 12px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--color-border-2);
}

.config-group-title:not(:first-child) {
  margin-top: 22px;
}

.config-group-count {
  padding: 0 6px;
  border-radius: 8px;
  background: var(--color-fill-2);
  font-size: 11px;
  font-weight: 400;
  line-height: 16px;
  color: var(--color-text-3);
}

.config-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 16px;
}

.config-grid .config-wide {
  grid-column: span 2;
}

.cfg-json :deep(textarea) {
  font-family: 'JetBrains Mono', Consolas, monospace;
  font-size: 12px;
}

.config-encrypted-hint {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--color-text-3);
  margin-top: 2px;
  line-height: 1.5;
}

.config-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--color-text-3);
}

.config-dot.is-set {
  background: var(--ta-success);
}

.config-dot.is-changed {
  background: var(--ta-warning);
}

.config-dot.is-empty {
  background: var(--color-border-2);
}

.cfg-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 6px;
  font-size: 12px;
  color: var(--color-text-3);
}

@media (max-width: 640px) {
  .config-grid {
    grid-template-columns: 1fr;
  }
  .config-grid .config-wide {
    grid-column: span 1;
  }
  .cfg-search {
    width: 120px;
  }
}
</style>
