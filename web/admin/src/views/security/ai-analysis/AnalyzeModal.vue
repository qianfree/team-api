<script setup lang="ts">
import { ref, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import { useTenantOptions } from '@/composables/useTenantOptions'

// 发起按需分析弹窗（ai_analysis:analyze 权限入口）。
// 租户远程搜索；目标成员按租户远程搜索，无 member:view 权限（接口 403）时
// 自动降级为手输成员 ID；时间范围后端校验（单次 ≤31 天、起止有序）。

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'submitted'): void
}>()

const { tenantOptions, fetchTenantOptions, handleTenantSearch } = useTenantOptions()

const submitting = ref(false)
const form = ref({
  tenant_id: undefined as number | undefined,
  user_id: undefined as number | undefined,
  range: [] as string[],
})

// 目标成员下拉：选租户后远程搜索该租户成员；无权限时降级为手输用户 ID
const memberOptions = ref<{ label: string; value: number }[]>([])
const memberSearchFailed = ref(false)
let memberTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => props.visible,
  (visible) => {
    if (visible) fetchTenantOptions()
  },
)

async function fetchMembers(keyword = '') {
  if (!form.value.tenant_id) return
  try {
    const res: any = await request.get('/admin/members', {
      params: { page: 1, page_size: 50, tenant_id: form.value.tenant_id, keyword },
    })
    const list = res.data?.data?.list || []
    memberOptions.value = list.map((m: any) => ({
      label: `${m.username}${m.display_name && m.display_name !== m.username ? `（${m.display_name}）` : ''}`,
      value: m.id,
    }))
    memberSearchFailed.value = false
  } catch {
    memberSearchFailed.value = true
    memberOptions.value = []
  }
}

function handleMemberSearch(value: string) {
  if (memberTimer) clearTimeout(memberTimer)
  memberTimer = setTimeout(() => fetchMembers(value), 300)
}

async function submit() {
  if (!form.value.tenant_id) {
    Message.warning(tr('security.analyze.tenantRequired'))
    return false
  }
  if (!form.value.range || form.value.range.length !== 2) {
    Message.warning(tr('security.analyze.rangeRequired'))
    return false
  }
  submitting.value = true
  try {
    const payload: Record<string, any> = {
      tenant_id: form.value.tenant_id,
      time_start: form.value.range[0],
      time_end: form.value.range[1],
    }
    if (form.value.user_id) payload.user_id = form.value.user_id

    const res: any = await request.post('/admin/ai-analysis/analyze', payload)
    Message.success(tr('security.analyze.createdMsg', { id: res.data?.data?.job_id }))
    emit('update:visible', false)
    emit('submitted')
    return true
  } catch {
    return false
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <AModal
    :visible="visible"
    :title="$t('security.analyze.title')"
    :mask-closable="false"
    :width="520"
    :ok-loading="submitting"
    :on-before-ok="submit"
    @update:visible="emit('update:visible', $event)"
    @cancel="emit('update:visible', false)"
  >
    <AForm :model="form" layout="vertical">
      <AFormItem :label="$t('security.analyze.labelTenant')" required>
        <ASelect
          v-model="form.tenant_id"
          :options="tenantOptions"
          :placeholder="$t('security.analyze.tenantPlaceholder')"
          allow-search allow-clear
          :filter-option="false"
          @search="handleTenantSearch"
          @change="() => { form.user_id = undefined; fetchMembers() }"
        />
      </AFormItem>
      <AFormItem :label="$t('security.analyze.labelMember')">
        <ASelect
          v-if="!memberSearchFailed"
          v-model="form.user_id"
          :options="memberOptions"
          :placeholder="$t('security.analyze.memberPlaceholder')"
          allow-search allow-clear
          :filter-option="false"
          :disabled="!form.tenant_id"
          @search="handleMemberSearch"
        />
        <AInputNumber
          v-else
          v-model="form.user_id"
          :placeholder="$t('security.analyze.memberIdPlaceholder')"
          :min="1"
          style="width: 100%"
        />
      </AFormItem>
      <AFormItem :label="$t('security.analyze.labelRange')" required :extra="$t('security.analyze.rangeExtra')">
        <ResponsiveRangePicker
          v-model="form.range"
          style="width: 100%"
          show-time
          value-format="YYYY-MM-DD HH:mm:ss"
        />
      </AFormItem>
    </AForm>
  </AModal>
</template>
