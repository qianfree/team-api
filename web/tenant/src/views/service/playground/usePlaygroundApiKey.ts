import { ref, onMounted, computed } from 'vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

export interface ApiKeyItem {
	id: number
	name: string
	key_prefix: string
	status: string
	scope: string
}

export function usePlaygroundApiKey() {
	const apiKeys = ref<ApiKeyItem[]>([])
	const selectedKeyId = ref<number | null>(null)
	const revealedKey = ref<string | null>(null)
	const loading = ref(true)
	const error = ref<string | null>(null)

	const selectedKey = computed(() =>
		apiKeys.value.find((k) => k.id === selectedKeyId.value) ?? null,
	)

	async function fetchKeys() {
		try {
			loading.value = true
			error.value = null
			const res = await request.get('/tenant/api-keys', {
				params: { key_type: 'personal', validity: 'valid', page: 1, page_size: 100 },
			})
			const list: ApiKeyItem[] = res.data?.data?.list ?? []
			// 后端 validity=valid 已过滤禁用/过期密钥，此处再按 active 兜底一次
			apiKeys.value = list.filter((k: ApiKeyItem) => k.status === 'active')

			if (apiKeys.value.length > 0) {
				selectedKeyId.value = apiKeys.value[0].id
				await revealSelectedKey()
			} else {
				error.value = tr('playground.apiKeys.noKeys')
			}
		} catch {
			error.value = tr('playground.apiKeys.listFailed')
		} finally {
			loading.value = false
		}
	}

	async function revealSelectedKey() {
		if (!selectedKeyId.value) {
			revealedKey.value = null
			return
		}
		try {
			const res = await request.get(`/tenant/api-keys/${selectedKeyId.value}/value`)
			revealedKey.value = res.data?.data?.key ?? null
		} catch {
			revealedKey.value = null
			error.value = tr('playground.apiKeys.revealFailed')
		}
	}

	async function selectKey(id: number) {
		selectedKeyId.value = id
		await revealSelectedKey()
	}

	onMounted(fetchKeys)

	return {
		apiKeys,
		selectedKeyId,
		selectedKey,
		revealedKey,
		loading,
		error,
		selectKey,
	}
}
