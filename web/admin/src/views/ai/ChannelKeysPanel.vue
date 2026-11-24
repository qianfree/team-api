<template>
  <ACard :bordered="false" class="mb-4">
    <template #title>
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-3">
          <span>渠道 Key（{{ keys.length }} 个 · 顺序即调度优先级）</span>
          <AButton
            v-if="keys.length && abilities.length"
            type="text"
            size="mini"
            class="batch-entry"
            @click="emit('batch-merge')"
          >批量归并模型名</AButton>
        </div>
        <AButton type="primary" size="small" @click="openAddModal">+ 添加 Key</AButton>
      </div>
    </template>

    <AAlert v-if="keys.length === 0" type="warning">渠道没有任何 Key，调度不可用，请先添加。</AAlert>

    <ACollapse v-else v-model:active-key="expandedKeys" :bordered="false">
      <ACollapseItem v-for="(k, idx) in keys" :key="k.id" :header="k.name">
        <template #header>
          <div class="flex items-center gap-2 flex-wrap" style="padding: 2px 0;">
            <span :style="{ background: dotColor(idx) }" class="key-dot" />
            <span style="font-weight: 600;">{{ k.name }}</span>
            <ATag size="small" :color="sourceColor[k.source_kind] || 'gray'">{{ sourceLabel[k.source_kind] || k.source_kind }}</ATag>
            <ATag size="small" color="arcoblue">优先级 {{ k.priority }}</ATag>
            <ATag size="small" :color="k.status === 'active' ? 'green' : 'orangered'">
              {{ k.status === 'active' ? '正常' : '已禁用' }}
            </ATag>
            <ATag v-if="(k.cooldown_remaining ?? 0) > 0" color="orangered" size="small">
              冷却中 · {{ formatCooldown(k.cooldown_remaining) }}
            </ATag>
            <ATag v-if="k.key_type === 'oauth'" size="small">OAuth</ATag>
            <span class="text-xs" style="color: var(--color-text-3);">
              {{ modelCountText(k.id) }}
            </span>
            <ATooltip :content="`最近使用：${k.last_used_at || '从未使用'}${k.last_error ? '；上次错误：' + k.last_error : ''}`">
              <IconInfoCircle class="cursor-help" style="color: var(--color-text-3);" />
            </ATooltip>
          </div>
        </template>

        <template #extra>
          <div class="flex items-center gap-1" @click.stop>
            <AButton v-if="(k.cooldown_remaining ?? 0) > 0" type="text" size="mini" @click.stop="resetCooldown(k)">重置冷却</AButton>
            <AButton type="text" size="mini" :loading="fetchingKeyId === k.id" @click.stop="fetchUpstream(k)">拉取模型</AButton>
            <AButton type="text" size="mini" @click.stop="openEditModal(k)">编辑</AButton>
            <APopconfirm type="warning" :ok-text="'删除'" :cancel-text="'取消'" @ok="deleteKey(k)">
              删除该 Key 及其全部模型绑定？
              <template #title>
                <div>确定删除 Key「{{ k.name }}」？</div>
                <div v-if="exclusiveModels(k.id).length" style="color: rgb(var(--red-6)); margin-top: 4px;">
                  {{ exclusiveModels(k.id).length }} 个模型仅由该 Key 服务（{{ exclusiveModels(k.id).slice(0, 3).join('、') }}{{ exclusiveModels(k.id).length > 3 ? ' 等' : '' }}），删除后这些模型在本渠道不可用。
                </div>
              </template>
            </APopconfirm>
          </div>
        </template>

        <div v-if="modelsOf(k.id) === null" class="text-xs" style="color: var(--color-text-3); padding: 4px 0;">展开后加载模型范围…</div>
        <template v-else>
          <AAlert v-if="modelsOf(k.id)!.wildcard" type="info" style="margin-bottom: 8px;">
            该 Key 未绑定模型范围，<b>服务渠道全部模型（通配）</b>。添加第一条绑定后将从「全部模型」收缩为「仅所列模型」。
          </AAlert>
          <ATable
            :columns="modelColumns"
            :data="modelsOf(k.id)!.list"
            :bordered="false"
            :pagination="false"
            size="small"
            row-key="id"
          >
            <template #model-name="{ record }">
              <div class="flex items-center" style="gap: 4px;">
                <span v-if="record.model_name" style="font-family: monospace;">{{ record.model_name }}</span>
                <ATag v-else color="orangered" size="small">未映射</ATag>
                <AButton
                  v-if="record.model_name"
                  type="text"
                  size="mini"
                  class="merge-mini"
                  @click="emit('merge-model', record.model_name)"
                >归并</AButton>
              </div>
            </template>
            <template #upstream="{ record }">
              <AInput
                v-model="record.upstream_model"
                size="mini"
                placeholder="空 = 沿用渠道模型能力映射"
                style="max-width: 280px;"
                @blur="saveModels(k.id, '映射已保存')"
                @press-enter="($event.target as HTMLInputElement)?.blur()"
              />
            </template>
            <template #enabled="{ record }">
              <ASwitch
                :model-value="record.enabled"
                size="small"
                @change="(v: any) => { record.enabled = !!v; saveModels(k.id, record.enabled ? '已启用' : '已停用') }"
              />
            </template>
            <template #ops="{ record }">
              <APopconfirm type="warning" ok-text="移除" cancel-text="取消" @ok="removeModel(k.id, record)">
                <template #title>
                  移除后该 Key 不再服务此模型；
                  <span v-if="exclusiveModels(k.id).includes(record.model_name)" style="color: rgb(var(--red-6));">
                    这是它唯一的来源，模型将在本渠道不可用。
                  </span>
                </template>
                <AButton type="text" size="mini" status="danger">移除</AButton>
              </APopconfirm>
            </template>
          </ATable>

          <div class="flex items-center gap-2 mt-2 flex-wrap">
            <ASelect
              v-model="addModelDraft[k.id]"
              size="mini"
              placeholder="选择平台模型添加绑定"
              allow-search
              allow-clear
              :style="{ width: '260px' }"
              :options="bindableOptions(k.id)"
            />
            <AButton size="mini" type="outline" :disabled="!addModelDraft[k.id]" @click="addModel(k.id)">添加绑定</AButton>
            <span class="text-xs" style="color: var(--color-text-3);">模型目录 = 模型能力页的上架清单；绑定后该 Key 只服务所列模型 ∪ 其他通配 Key</span>
          </div>
        </template>
      </ACollapseItem>
    </ACollapse>

    <!-- 添加 Key -->
    <AModal v-model:visible="addModal.visible" title="添加 Key" :width="460" @before-ok="submitAdd">
      <AForm :model="addModal.form" layout="vertical">
        <AFormItem label="Key 名称" extra="建议填分组语义：官方 / 逆向 / 稳定F5；留空自动编号">
          <AInput v-model="addModal.form.name" placeholder="如：官方分组" allow-clear />
        </AFormItem>
        <AFormItem label="API Key" required>
          <AInputPassword v-model="addModal.form.api_key" placeholder="该分组的密钥" allow-clear />
        </AFormItem>
        <AFormItem label="优先级" extra="大者优先；相同按创建顺序。主 Key 建议大于备 Key">
          <AInputNumber v-model="addModal.form.priority" :min="0" :max="1000" />
        </AFormItem>
        <AFormItem label="来源标记">
          <ARadioGroup v-model="addModal.form.source_kind">
            <ARadio value="unknown">未标注</ARadio>
            <ARadio value="official">官方直连</ARadio>
            <ARadio value="reverse">逆向 / 聚合</ARadio>
          </ARadioGroup>
        </AFormItem>
      </AForm>
    </AModal>

    <!-- 编辑 Key -->
    <AModal v-model:visible="editModal.visible" :title="`编辑 Key：${editModal.origName}`" :width="460" @before-ok="submitEdit">
      <AForm :model="editModal.form" layout="vertical">
        <AFormItem label="Key 名称" required>
          <AInput v-model="editModal.form.name" allow-clear />
        </AFormItem>
        <AFormItem label="状态">
          <ARadioGroup v-model="editModal.form.status">
            <ARadio value="active">启用</ARadio>
            <ARadio value="disabled">禁用</ARadio>
          </ARadioGroup>
        </AFormItem>
        <AFormItem label="优先级">
          <AInputNumber v-model="editModal.form.priority" :min="0" :max="1000" />
        </AFormItem>
        <AFormItem label="来源标记">
          <ARadioGroup v-model="editModal.form.source_kind">
            <ARadio value="unknown">未标注</ARadio>
            <ARadio value="official">官方直连</ARadio>
            <ARadio value="reverse">逆向 / 聚合</ARadio>
          </ARadioGroup>
        </AFormItem>
        <AFormItem label="轮换密钥" extra="留空不更换；填写后原地轮换并自动清除该 Key 冷却">
          <AInputPassword v-model="editModal.form.api_key" placeholder="留空不更新" allow-clear />
        </AFormItem>
      </AForm>
    </AModal>
  </ACard>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import { IconInfoCircle } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { keyDotColor, keySourceColor, keySourceLabel } from '@/constants/channel'
import { payloadOf } from '@/composables/useChannelKeys'
import type { ChannelKey, ChannelKeysStore, KeyModelRow } from '@/composables/useChannelKeys'

const props = defineProps<{ channelId: string; abilities: string[]; store: ChannelKeysStore }>()
const emit = defineEmits<{
  (e: 'changed'): void
  /** 归并模型名：由父级统一打开弹窗（模型目录用的是同一个弹窗） */
  (e: 'merge-model', modelName: string): void
  /** 批量归并：同样由父级统一打开弹窗 */
  (e: 'batch-merge'): void
}>()

// Key 与模型范围由父级统一持有：模型清单（本面板）与模型目录是同一份数据的两种视图，
// 各自请求会导致「在这儿改了映射，切过去还是旧的」。这里只做渲染与交互。
const keys = props.store.keys
const keyModels = props.store.keyModels
const loadKeys = () => props.store.loadKeys()
const loadKeyModels = (keyId: number) => props.store.loadKeyModels(keyId)

const expandedKeys = ref<(string | number)[]>([])
const addModelDraft = reactive<Record<number, string | undefined>>({})
const fetchingKeyId = ref(0)

const sourceLabel = keySourceLabel
const sourceColor = keySourceColor
const dotColor = keyDotColor

function formatCooldown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds || 0))
  if (s < 60) return `${s}s`
  if (s < 3600) return `${Math.floor(s / 60)}m${s % 60 ? s % 60 + 's' : ''}`
  return `${Math.floor(s / 3600)}h${Math.floor((s % 3600) / 60) ? Math.floor((s % 3600) / 60) + 'm' : ''}`
}

const modelColumns = [
  { title: '平台模型', dataIndex: 'model_name', slotName: 'model-name', width: 220 },
  { title: '上游模型名（Key 级覆盖）', dataIndex: 'upstream_model', slotName: 'upstream' },
  { title: '服务', dataIndex: 'enabled', slotName: 'enabled', width: 80 },
  { title: '操作', slotName: 'ops', width: 80 },
]

function modelsOf(keyId: number) { return keyModels.value[keyId] ?? null }
function modelCountText(keyId: number): string {
  const m = modelsOf(keyId)
  if (m === null) return '模型范围未加载'
  if (m.wildcard) return '全部模型（通配）'
  return `${m.list.length} 个模型`
}
// 该 Key 独占服务的模型（其他 Key 都不服务）——删除影响提示用
function exclusiveModels(keyId: number): string[] {
  const m = modelsOf(keyId)
  if (!m) return []
  return m.list.filter(r => r.model_name && r.enabled)
    .map(r => r.model_name)
    .filter(name => !keys.value.some(other => {
      if (other.id === keyId || other.status !== 'active') return false
      const om = modelsOf(other.id)
      // 通配 Key 服务全部
      if (om && om.wildcard) return true
      return !!om?.list.some(x => x.model_name === name && x.enabled)
    }))
}
function bindableOptions(keyId: number) {
  const bound = new Set((modelsOf(keyId)?.list ?? []).map(r => r.model_name))
  return props.abilities.filter(n => !bound.has(n)).map(n => ({ label: n, value: n }))
}

watch(expandedKeys, list => {
  for (const id of list) {
    const kid = Number(id)
    if (keyModels.value[kid] === undefined) loadKeyModels(kid)
  }
})

// 保存该 Key 的模型范围（整表替换；通配收缩二次确认）
async function saveModels(keyId: number, okMsg: string, force = false) {
  const m = modelsOf(keyId)
  if (!m) return
  if (!force && m.wildcard && m.list.length > 0) {
    // 通配 → 显式：首次收缩确认
    //（wildcard 状态下 list 只可能是未映射占位行；映射行添加走 addModel）
  }
  try {
    await request.put(`/admin/channels/${props.channelId}/keys/${keyId}/models`, {
      models: m.list.filter(r => r.model_name),
    })
    if (okMsg) Message.success(okMsg)
    await loadKeyModels(keyId)
    emit('changed')
  } catch {
    await loadKeyModels(keyId) // 失败回滚为服务端状态
  }
}

async function addModel(keyId: number) {
  const name = addModelDraft[keyId]
  if (!name) return
  const m = modelsOf(keyId)
  if (!m) return
  const wasWildcard = m.wildcard
  m.list = [...m.list.filter(r => r.model_name), { id: 0, model_name: name, upstream_model: '', enabled: true }]
  if (wasWildcard) {
    // 通配收缩确认（A 稿 §3.4.7：添加首条记录即从「全部」收缩为「仅这几条」）
    import('@arco-design/web-vue').then(({ Modal }) => {
      Modal.confirm({
        title: '确认收缩模型范围',
        content: `该 Key 当前服务渠道全部模型（通配）。添加绑定「${name}」后将收缩为仅服务所列模型，确定继续？`,
        okText: '收缩并添加',
        cancelText: '取消',
        onOk: () => doSave(keyId, '绑定已添加'),
        onCancel: () => loadKeyModels(keyId),
      })
    })
    return
  }
  await doSave(keyId, '绑定已添加')
}
async function doSave(keyId: number, msg: string) {
  await saveModels(keyId, msg)
  addModelDraft[keyId] = undefined
}

async function removeModel(keyId: number, record: KeyModelRow) {
  const m = modelsOf(keyId)
  if (!m) return
  m.list = m.list.filter(r => r.id !== record.id || r.model_name !== record.model_name)
  await saveModels(keyId, '已移除')
}

// 按 Key 拉取上游模型：拉取即导入（merge 模式双写 abilities 占位 + key_models 绑定）
async function fetchUpstream(k: ChannelKey) {
  fetchingKeyId.value = k.id
  try {
    const res: any = await request.get(`/admin/channels/${props.channelId}/upstream_models`, { params: { key_id: k.id } })
    // 拦截器返回完整 axios response：载荷在 res.data.data（见 useChannelKeys.payloadOf）
    const data = payloadOf(res)
    const list: { id: string }[] = data.list ?? []
    if (list.length === 0) {
      const groups: any[] = data.groups ?? []
      const err = groups.find(g => g.error)?.error
      Message.warning(err ? `拉取失败：${err}` : '上游未返回模型')
      return
    }
    await request.put(`/admin/channels/${props.channelId}/abilities`, {
      merge_mode: true,
      key_id: k.id,
      abilities: list.map(m => ({ model_name: m.id, upstream_model: m.id })),
    })
    Message.success(`已导入 ${list.length} 个模型（合并模式，不影响已有定价与上架）`)
    await loadKeyModels(k.id)
    if (!expandedKeys.value.includes(k.id)) expandedKeys.value = [...expandedKeys.value, k.id]
    emit('changed')
  } finally { fetchingKeyId.value = 0 }
}

async function resetCooldown(k: ChannelKey) {
  await request.put(`/admin/channels/${props.channelId}/keys/${k.id}`, { reset_cooldown: true })
  Message.success('冷却已重置')
  await loadKeys()
}

async function deleteKey(k: ChannelKey) {
  try {
    await request.delete(`/admin/channels/${props.channelId}/keys/${k.id}`)
    Message.success('Key 已删除')
    await loadKeys()
    emit('changed')
  } catch { /* 拦截器已提示 */ }
}

// === 添加 Key ===
const addModal = reactive({
  visible: false,
  form: { name: '', api_key: '', priority: 0, source_kind: 'unknown' },
})
function openAddModal() {
  addModal.form = { name: '', api_key: '', priority: 0, source_kind: 'unknown' }
  addModal.visible = true
}
async function submitAdd(done: () => void): Promise<boolean | void> {
  if (!addModal.form.api_key) { Message.warning('请输入 API Key'); return false }
  try {
    await request.post(`/admin/channels/${props.channelId}/keys`, addModal.form)
    Message.success('Key 已添加（未绑定模型 = 服务全部模型）')
    done()
    await loadKeys()
    emit('changed')
  } catch { return false }
}

// === 编辑 Key ===
const editModal = reactive({
  visible: false, keyId: 0, origName: '',
  form: { name: '', status: 'active', priority: 0, source_kind: 'unknown', api_key: '' },
})
function openEditModal(k: ChannelKey) {
  editModal.keyId = k.id
  editModal.origName = k.name
  editModal.form = {
    name: k.name, status: k.status, priority: k.priority,
    source_kind: k.source_kind || 'unknown', api_key: '',
  }
  editModal.visible = true
}
async function submitEdit(done: () => void): Promise<boolean | void> {
  if (!editModal.form.name.trim()) { Message.warning('Key 名称不能为空'); return false }
  try {
    const payload: Record<string, any> = {
      name: editModal.form.name.trim(),
      status: editModal.form.status,
      priority: editModal.form.priority,
      source_kind: editModal.form.source_kind,
    }
    if (editModal.form.api_key) payload.api_key = editModal.form.api_key
    await request.put(`/admin/channels/${props.channelId}/keys/${editModal.keyId}`, payload)
    Message.success('Key 已更新')
    done()
    await loadKeys()
    emit('changed')
  } catch { return false }
}

onMounted(() => { void loadKeys() })

/** 供模型目录跳转：展开指定 Key 的模型列表 */
function expand(keyId: number) {
  if (!expandedKeys.value.includes(keyId)) expandedKeys.value = [...expandedKeys.value, keyId]
}

defineExpose({ refresh: loadKeys, expand })
</script>

<style scoped>
.key-dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; flex: none; }
/* 归并入口常驻但弱化：带日期后缀的模型名一眼能改，又不抢平台模型名的视觉权重 */
.merge-mini {
  padding: 0 4px;
  height: auto;
  font-size: 11px;
  color: var(--color-text-3);
}
.merge-mini:hover {
  color: rgb(var(--primary-6));
}
/* 卡片头部的批量入口：比行内「归并」显眼一点，但不抢主按钮 */
.batch-entry {
  padding: 0 4px;
  height: auto;
  font-size: 12px;
  color: var(--color-text-3);
}
.batch-entry:hover {
  color: rgb(var(--primary-6));
}
</style>
