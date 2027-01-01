<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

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
    Message.success(tr('tenant.list.updated'))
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
    <ACard :bordered="false" :title="$t('tenant.info.configTitle')" class="lg:col-span-3">
      <template #extra>
        <AButton type="primary" size="small" :loading="editLoading" @click="saveEdit">{{ $t('tenant.info.save') }}</AButton>
      </template>
      <AForm :model="editForm" layout="vertical">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
          <AFormItem :label="$t('tenant.list.name')">
            <AInput v-model="editForm.name" />
          </AFormItem>
          <AFormItem :label="$t('tenant.info.level')" :extra="$t('tenant.info.levelExtra')">
            <ASelect v-model="editForm.level" allow-clear :placeholder="$t('tenant.info.levelPlaceholder')">
              <AOption v-for="opt in levelOptions" :key="opt.level" :value="opt.level">
                {{ opt.name }}{{ $t('tenant.common.levelPercent', { percent: (opt.price_multiplier * 100).toFixed(0) }) }}
              </AOption>
            </ASelect>
          </AFormItem>
          <AFormItem :label="$t('tenant.list.maxMembers')" :extra="$t('tenant.info.followLevelExtra')">
            <AInputNumber v-model="editForm.max_members" :min="1" allow-clear :placeholder="$t('tenant.info.followLevelPlaceholder')" />
          </AFormItem>
          <AFormItem :label="$t('tenant.list.concurrency')" :extra="$t('tenant.info.concurrencyExtra')">
            <AInputNumber v-model="editForm.max_concurrency" :min="0" allow-clear :placeholder="$t('tenant.info.followLevelPlaceholder')" />
          </AFormItem>
          <AFormItem :label="$t('tenant.list.tags')" :extra="$t('tenant.list.tagsExtra')" class="md:col-span-2">
            <AInputTag v-model="editForm.tags" :max-tag-count="10" :placeholder="$t('tenant.list.tagsPlaceholder')" allow-clear />
          </AFormItem>
          <AFormItem :label="$t('tenant.list.remark')" :extra="$t('tenant.list.remarkExtra')" class="md:col-span-2" :style="{ marginBottom: 0 }">
            <ATextarea v-model="editForm.remark" :placeholder="$t('tenant.list.remarkPlaceholder')" :max-length="1000" show-word-limit :auto-size="{ minRows: 3, maxRows: 6 }" />
          </AFormItem>
        </div>
      </AForm>
    </ACard>

    <!-- 右：当前生效值（只读参照） -->
    <ACard :bordered="false" :title="$t('tenant.info.currentTitle')" class="lg:col-span-2">
      <ADescriptions :column="1" bordered size="medium" :label-style="{ width: '96px' }">
        <ADescriptionsItem :label="$t('tenant.info.level')">
          <template v-if="currentLevel">
            {{ currentLevel.name }}
            <ATag v-if="currentLevel.price_multiplier" size="small" color="green" class="ml-1">
              {{ $t('tenant.info.priceTag', { percent: (currentLevel.price_multiplier * 100).toFixed(0) }) }}
            </ATag>
          </template>
          <template v-else>{{ detail.level_name || (detail.level ? `Lv.${detail.level}` : '-') }}</template>
        </ADescriptionsItem>
        <ADescriptionsItem :label="$t('tenant.info.membersLimit')">
          {{ detail.member_count || 0 }} / {{ getEffectiveMaxMembers() || $t('tenant.common.unlimited') }}
          <ATag size="small" :color="detail.max_members != null ? 'arcoblue' : 'gray'" class="ml-1">
            {{ detail.max_members != null ? $t('tenant.common.customTag') : $t('tenant.common.followLevel') }}
          </ATag>
        </ADescriptionsItem>
        <ADescriptionsItem :label="$t('tenant.list.concurrency')">
          {{ getEffectiveMaxConcurrency() || $t('tenant.common.unlimited') }}
          <ATag size="small" :color="detail.max_concurrency != null ? 'arcoblue' : 'gray'" class="ml-1">
            {{ detail.max_concurrency != null ? $t('tenant.common.customTag') : $t('tenant.common.followLevel') }}
          </ATag>
        </ADescriptionsItem>
        <ADescriptionsItem :label="$t('tenant.common.totalConsumed')">
          <span class="money">{{ formatBilling(detail.total_consumed, 6) }}</span>
        </ADescriptionsItem>
        <ADescriptionsItem :label="$t('tenant.common.createdAt')">{{ detail.created_at }}</ADescriptionsItem>
        <ADescriptionsItem :label="$t('tenant.common.updatedAt')">{{ detail.updated_at }}</ADescriptionsItem>
      </ADescriptions>
    </ACard>
  </div>
</template>

<style scoped>
@import './common.css';
</style>
