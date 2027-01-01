<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { formatBilling } from '@/composables/useCurrency'

const props = defineProps<{
  tenantId: string
  detail: any | null
}>()

const emit = defineEmits<{
  'refresh-detail': []
}>()

const editLoading = ref(false)
const editForm = reactive({
  name: '',
  level: null as number | null,
  max_members: null as number | null,
  max_concurrency: null as number | null,
  tags: [] as string[],
  remark: '',
})

// 等级配置选项（后端接口）
const levelOptions = ref<any[]>([])

async function fetchLevelOptions() {
  try {
    const res: any = await request.get('/admin/tenant-level-configs')
    levelOptions.value = res.data?.data?.list || res.data?.list || []
  } catch {
  }
}

// 当前等级配置（后端详情只带 level/level_name，倍率从等级列表取）
const currentLevel = computed(() => levelOptions.value.find((l: any) => l.level === props.detail?.level) || null)

// 生效的最大成员数（自定义值优先，回退等级配置）
function getEffectiveMaxMembers() {
  if (props.detail?.max_members != null) return props.detail.max_members
  if (props.detail?.effective_max_members != null) return props.detail.effective_max_members
  if (props.detail?.level_config?.max_members != null) return props.detail.level_config.max_members
  const cfg = levelOptions.value.find((l: any) => l.level === props.detail?.level)
  return cfg?.max_members ?? null
}

// 生效的并发上限（自定义值优先，回退等级配置）
function getEffectiveMaxConcurrency() {
  if (props.detail?.max_concurrency != null) return props.detail.max_concurrency
  if (props.detail?.effective_max_concurrency != null) return props.detail.effective_max_concurrency
  if (props.detail?.level_config?.max_concurrency != null) return props.detail.level_config.max_concurrency
  const cfg = levelOptions.value.find((l: any) => l.level === props.detail?.level)
  return cfg?.max_concurrency ?? null
}

// detail 就绪或刷新后回填编辑表单（原版 onMounted 未 await fetchDetail 就回填导致表单永远为空）
watch(() => props.detail, (d) => {
  if (!d) return
  editForm.name = d.name || ''
  editForm.level = d.level ?? null
  editForm.max_members = d.max_members ?? null
  editForm.max_concurrency = d.max_concurrency ?? null
  editForm.tags = Array.isArray(d.tags) ? [...d.tags] : []
  editForm.remark = d.remark || ''
}, { immediate: true })

async function saveEdit() {
  editLoading.value = true
  try {
    await request.put(`/admin/tenants/${props.tenantId}`, editForm)
    Message.success('更新成功')
    emit('refresh-detail')
  } catch {
  } finally {
    editLoading.value = false
  }
}

onMounted(fetchLevelOptions)
</script>

<template>
  <div class="grid grid-cols-1 gap-4 lg:grid-cols-5">
    <!-- 左：可编辑配置（主操作区） -->
    <ACard :bordered="false" title="基本配置" class="lg:col-span-3">
      <template #extra>
        <AButton type="primary" size="small" :loading="editLoading" @click="saveEdit">保存</AButton>
      </template>
      <AForm :model="editForm" layout="vertical">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
          <AFormItem label="租户名称">
            <AInput v-model="editForm.name" />
          </AFormItem>
          <AFormItem label="等级" extra="调整等级会同步重置成员数与并发上限为该等级配置">
            <ASelect v-model="editForm.level" allow-clear placeholder="选择等级">
              <AOption v-for="opt in levelOptions" :key="opt.level" :value="opt.level">
                {{ opt.name }}（{{ (opt.price_multiplier * 100).toFixed(0) }}%）
              </AOption>
            </ASelect>
          </AFormItem>
          <AFormItem label="最大成员数" extra="留空跟随等级配置">
            <AInputNumber v-model="editForm.max_members" :min="1" allow-clear placeholder="跟随等级" />
          </AFormItem>
          <AFormItem label="并发上限" extra="留空跟随等级配置，0 表示不限">
            <AInputNumber v-model="editForm.max_concurrency" :min="0" allow-clear placeholder="跟随等级" />
          </AFormItem>
          <AFormItem label="标签" extra="最多 10 个，每个不超过 30 字符" class="md:col-span-2">
            <AInputTag v-model="editForm.tags" :max-tag-count="10" placeholder="输入后回车添加标签" allow-clear />
          </AFormItem>
          <AFormItem label="备注" extra="仅管理后台可见" class="md:col-span-2" :style="{ marginBottom: 0 }">
            <ATextarea v-model="editForm.remark" placeholder="运营备注（最长 1000 字符）" :max-length="1000" show-word-limit :auto-size="{ minRows: 3, maxRows: 6 }" />
          </AFormItem>
        </div>
      </AForm>
    </ACard>

    <!-- 右：当前生效值（只读参照） -->
    <ACard :bordered="false" title="当前生效" class="lg:col-span-2">
      <ADescriptions :column="1" bordered size="medium" :label-style="{ width: '96px' }">
        <ADescriptionsItem label="等级">
          <template v-if="currentLevel">
            {{ currentLevel.name }}
            <ATag v-if="currentLevel.price_multiplier" size="small" color="green" class="ml-1">
              价格 {{ (currentLevel.price_multiplier * 100).toFixed(0) }}%
            </ATag>
          </template>
          <template v-else>{{ detail.level_name || (detail.level ? `Lv.${detail.level}` : '-') }}</template>
        </ADescriptionsItem>
        <ADescriptionsItem label="成员上限">
          {{ detail.member_count || 0 }} / {{ getEffectiveMaxMembers() || '不限' }}
          <ATag size="small" :color="detail.max_members != null ? 'arcoblue' : 'gray'" class="ml-1">
            {{ detail.max_members != null ? '自定义' : '跟随等级' }}
          </ATag>
        </ADescriptionsItem>
        <ADescriptionsItem label="并发上限">
          {{ getEffectiveMaxConcurrency() || '不限' }}
          <ATag size="small" :color="detail.max_concurrency != null ? 'arcoblue' : 'gray'" class="ml-1">
            {{ detail.max_concurrency != null ? '自定义' : '跟随等级' }}
          </ATag>
        </ADescriptionsItem>
        <ADescriptionsItem label="累计消费">
          <span class="money">{{ formatBilling(detail.total_consumed, 6) }}</span>
        </ADescriptionsItem>
        <ADescriptionsItem label="创建时间">{{ detail.created_at }}</ADescriptionsItem>
        <ADescriptionsItem label="更新时间">{{ detail.updated_at }}</ADescriptionsItem>
      </ADescriptions>
    </ACard>
  </div>
</template>

<style scoped>
@import './common.css';
</style>
